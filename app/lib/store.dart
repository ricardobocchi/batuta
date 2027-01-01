import 'dart:async';

import 'package:flutter/foundation.dart';

import 'api.dart';
import 'models.dart';

/// Onde a sessão fica guardada entre uma abertura e outra.
abstract interface class SessionStorage {
  Future<(String, String)?> read();
  Future<void> write(String server, String token);
  Future<void> clear();
}

/// Estado do aplicativo. Os avisos do servidor dizem o que buscar de novo.
class Store extends ChangeNotifier {
  Store(this._storage, {Api Function(Uri server, String? token)? connect})
    : _connect = connect ?? ((server, token) => Api(server, token: token));

  final SessionStorage _storage;
  final Api Function(Uri, String?) _connect;
  final _changes = StreamController<Json>.broadcast();

  static const _retry = Duration(seconds: 3);

  Api? _api;
  StreamSubscription<Json>? _stream;
  Timer? _again;
  bool _active = true;

  /// 0: Pendências, 1: Tarefas, 2: Assistente.
  int tab = 0;
  bool ready = false;
  bool online = false;

  /// Os dados já chegaram ao menos uma vez nesta sessão.
  bool loaded = false;
  String server = '';
  List<Item> items = const [];
  List<AgentRequest> requests = const [];
  List<Proposal> actions = const [];
  List<Message> assistant = const [];
  Json? turn;
  List<Json> _projects = const [];
  List<Json> _runners = const [];

  /// Por tarefa; 0 é o Assistente.
  final live = <int, Live>{};

  bool get signedIn => _api != null;
  Api get api => _api!;

  /// Vazio: a conexão foi refeita, e qualquer coisa pode ter mudado.
  Stream<Json> get changes => _changes.stream;

  List<AgentRequest> get blocking => requests.where((r) => r.blocking).toList();
  List<Proposal> get proposals => actions.where((a) => a.open).toList();
  int get pending => blocking.length + proposals.length;
  bool get assistantRunning => turn?['state'] == 'running';

  Future<void> start() async {
    final saved = await _storage.read();
    if (saved != null) {
      server = saved.$1;
      _open(saved.$2);
    }
    ready = true;
    notifyListeners();
  }

  /// Devolve falso quando o servidor pede o código da verificação em duas etapas.
  Future<bool> signIn(String address, String username, String password, String code) async {
    final uri = parseServer(address);
    final api = _connect(uri, null);
    final Json reply;
    try {
      reply =
          await api.post('/login', {'username': username, 'password': password, 'code': code, 'client': 'app'}) as Json;
    } finally {
      api.close();
    }
    if (reply['needsCode'] == true) return false;
    if ((reply['user'] as Json)['setupRequired'] == true) {
      throw ApiException(403, 'Ative a verificação em duas etapas pelo navegador antes de usar o aplicativo.');
    }
    final token = reply['token'] as String;
    server = uri.toString();
    await _storage.write(server, token);
    _open(token);
    notifyListeners();
    return true;
  }

  Future<void> signOut({bool tellServer = true}) async {
    final api = _api;
    _disconnect();
    _api = null;
    loaded = false;
    tab = 0;
    items = const [];
    requests = const [];
    actions = const [];
    assistant = const [];
    turn = null;
    live.clear();
    await _storage.clear();
    notifyListeners();
    if (api == null) return;
    try {
      if (tellServer) await api.post('/logout');
    } on ApiException {
      // Sem conexão: o token já foi apagado daqui.
    } finally {
      api.close();
    }
  }

  void showTab(int value) {
    tab = value;
    notifyListeners();
  }

  /// Entrega ao servidor o token que o sistema deu a este aparelho para receber notificações.
  Future<void> registerPush(String token, String os) async {
    try {
      await _api?.post('/me/push', {'token': token, 'os': os, 'debug': kDebugMode});
    } on ApiException catch (e) {
      debugPrint('notificações: $e'); // tenta de novo na próxima vez que o aplicativo abrir
    }
  }

  void _open(String token) {
    _api = _connect(Uri.parse(server), token);
    _listen();
  }

  /// Em segundo plano o sistema corta a conexão; ao voltar, tudo é buscado de novo.
  void setActive(bool active) {
    if (_active == active) return;
    _active = active;
    if (active) {
      _listen();
    } else {
      _disconnect();
    }
  }

  void _disconnect() {
    _again?.cancel();
    unawaited(_stream?.cancel());
    _stream = null;
  }

  void _listen() {
    if (_api == null || !_active) return;
    _disconnect();
    unawaited(refresh());
    _stream = _api!.changes().listen(_onChange, onError: _lost, onDone: () => _lost(null), cancelOnError: true);
  }

  void _lost(Object? error) {
    if (error is ApiException && error.status == 401) {
      unawaited(signOut(tellServer: false));
      return;
    }
    _stream = null;
    online = false;
    notifyListeners();
    _again?.cancel();
    _again = Timer(_retry, _listen);
  }

  void _onChange(Json c) {
    switch (c['topic']) {
      case null:
        online = true;
        unawaited(refresh());
      case 'live':
        final l = c['live'] as Json;
        live[(c['itemId'] as int?) ?? 0] = Live(l['kind'] as String, l['text'] as String);
        notifyListeners();
      case 'items':
        unawaited(_load(_loadItems));
      case 'requests':
        unawaited(_load(_loadRequests));
      case 'assistant':
        unawaited(_load(_loadAssistant));
      case 'projects' || 'runners':
        unawaited(_load(_loadRunners));
    }
    _changes.add(c);
  }

  Future<void> refresh() => _load(() => Future.wait([_loadItems(), _loadRequests(), _loadAssistant(), _loadRunners()]));

  Future<void> _load(Future<void> Function() work) async {
    try {
      await work();
      loaded = true;
      online = true;
    } on ApiException catch (e) {
      if (e.status == 401 && signedIn) return signOut(tellServer: false);
      if (e.status == 0) online = false;
    }
    notifyListeners();
  }

  /// Uma resposta que chega depois do logout, ou atrás de outra mais nova, é descartada.
  final _latest = <String, int>{};
  Future<void> _fetch(String path, void Function(dynamic) apply) async {
    final api = _api;
    if (api == null) return;
    final n = _latest[path] = (_latest[path] ?? 0) + 1;
    final data = await api.get(path);
    if (_api == api && _latest[path] == n) apply(data);
  }

  List<Json> _list(dynamic v) => (v as List).cast<Json>();

  Future<void> _loadItems() => _fetch('/items', (v) => items = _list(v).map(Item.new).toList());
  Future<void> _loadRequests() => _fetch('/requests', (v) => requests = _list(v).map(AgentRequest.new).toList());
  Future<void> _loadRunners() =>
      Future.wait([_fetch('/projects', (v) => _projects = _list(v)), _fetch('/runners', (v) => _runners = _list(v))]);
  Future<void> _loadAssistant() => _fetch('/assistant', (v) {
    final j = v as Json;
    turn = j['turn'] as Json?;
    assistant = _list(j['messages']).map(Message.new).toList();
    actions = _list(j['actions']).map(Proposal.new).toList();
  });

  List<String> _profiles(Json r) => (r['profiles'] as List).cast<String>();

  /// O perfil de IA para começar uma conversa: o último usado, se ainda existir.
  String? profileFor(int projectId, String? last) {
    final runnerId = _projects.where((p) => p['id'] == projectId).firstOrNull?['runnerId'];
    final runner = _runners.where((r) => r['id'] == runnerId && r['online'] == true).firstOrNull;
    if (runner == null) return null;
    final profiles = _profiles(runner);
    return profiles.contains(last) ? last : profiles.firstOrNull;
  }

  Future<void> answer(AgentRequest r, Json body) async {
    try {
      await api.post('/requests/${r.id}/answer', body);
    } finally {
      await _load(() => Future.wait([_loadRequests(), _loadItems()]));
    }
  }

  Future<void> decide(Proposal p, bool approve, String message) async {
    try {
      await api.post('/assistant/actions/${p.id}', {'approve': approve, 'message': message});
    } finally {
      await _load(_loadAssistant);
    }
  }

  Future<void> askAssistant(String text) async {
    final online = _runners.where((r) => r['online'] == true && r['revoked'] != true).toList();
    final runner = online.where((r) => r['id'] == turn?['runnerId']).firstOrNull ?? online.firstOrNull;
    if (runner == null) throw ApiException(409, 'Nenhuma máquina está conectada agora.');
    final profiles = _profiles(runner);
    final last = turn?['profile'] as String?;
    await api.post('/assistant/messages', {
      'text': text,
      'runnerId': runner['id'],
      'profile': profiles.contains(last) ? last : profiles.firstOrNull,
    });
    await _load(_loadAssistant);
  }

  @override
  void dispose() {
    _disconnect();
    unawaited(_changes.close());
    _api?.close();
    super.dispose();
  }
}
