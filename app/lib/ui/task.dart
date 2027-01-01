import 'dart:async';

import 'package:material_ui/material_ui.dart';

import '../api.dart';
import '../labels.dart';
import '../models.dart';
import '../store.dart';
import 'common.dart';
import 'request_card.dart';
import 'theme.dart';

/// A conversa com o agente de uma tarefa.
class TaskScreen extends StatefulWidget {
  const TaskScreen({super.key, required this.store, required this.id});
  final Store store;
  final int id;

  @override
  State<TaskScreen> createState() => _TaskScreenState();
}

class _TaskScreenState extends State<TaskScreen> {
  late final StreamSubscription<Json> _changes;
  List<Message> _messages = const [];
  List<Entry> _entries = const [];
  String? _lastProfile;
  String? _error;
  bool _loading = false, _again = false;

  /// Mensagens só são acrescentadas; a folga cobre as gravadas fora de ordem.
  static const _overlap = 20;

  @override
  void initState() {
    super.initState();
    _changes = widget.store.changes.listen((c) {
      if (c['topic'] == null || (c['topic'] == 'messages' && c['itemId'] == widget.id)) unawaited(_load());
    });
    unawaited(_load());
  }

  @override
  void dispose() {
    unawaited(_changes.cancel());
    super.dispose();
  }

  /// Uma busca por vez: avisos que chegam durante ela pedem só mais uma.
  Future<void> _load() async {
    if (_loading) {
      _again = true;
      return;
    }
    _loading = true;
    try {
      do {
        _again = false;
        final known = _messages.length > _overlap ? _messages.sublist(0, _messages.length - _overlap) : <Message>[];
        final after = known.lastOrNull?.id ?? 0;
        final fresh = (await widget.store.api.get('/items/${widget.id}/messages?after=$after') as List).cast<Json>();
        if (_lastProfile == null) {
          final detail = await widget.store.api.get('/items/${widget.id}') as Json;
          _lastProfile = (detail['lastRun'] as Json?)?['profile'] as String?;
        }
        if (!mounted) return;
        setState(() {
          _messages = [...known, ...fresh.map(Message.new)];
          _entries = toEntries(_messages);
          _error = null;
        });
      } while (_again);
    } on ApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    } finally {
      _loading = false;
    }
  }

  Future<void> _send(Item item, String text) async {
    final profile = widget.store.profileFor(item.projectId, _lastProfile);
    if (profile == null) throw ApiException(409, 'A máquina deste projeto está desconectada.');
    await widget.store.api.post('/items/${item.id}/messages', {'text': text, 'profile': profile});
    await _load();
  }

  @override
  Widget build(BuildContext context) => ListenableBuilder(
    listenable: widget.store,
    builder: (context, _) {
      final store = widget.store;
      final item = store.items.where((i) => i.id == widget.id).firstOrNull;
      if (item == null) {
        return Scaffold(
          appBar: AppBar(),
          body: Center(child: store.loaded ? const Text('Tarefa não encontrada.') : const CircularProgressIndicator()),
        );
      }
      final requests = store.requests.where((r) => r.itemId == item.id).toList();
      final state = itemState(item);
      final p = Palette.of(context);
      return Scaffold(
        appBar: AppBar(
          title: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(item.title, maxLines: 1, overflow: TextOverflow.ellipsis, style: const TextStyle(fontSize: 16)),
              Text(
                [item.project, state?.$1 ?? statusLabel[item.status] ?? item.status].join(', '),
                style: TextStyle(fontSize: 12.5, color: state == null ? p.soft : p.tone(state.$2)),
              ),
            ],
          ),
        ),
        body: Column(
          children: [
            Expanded(
              child: ChatList(
                children: [
                  if (item.description.isNotEmpty) AgentMarkdown(item.description),
                  if (_entries.isEmpty && _error == null)
                    Text('Nenhuma conversa ainda. Escreva para um agente começar.', style: TextStyle(color: p.soft)),
                  for (final e in _entries) EntryView(key: ValueKey(e.message.id), entry: e, running: item.running),
                  if (_error != null) Text(_error!, style: TextStyle(color: p.bad)),
                  if (item.running && !item.waiting)
                    WorkingNow(live: store.live[item.id], label: workingLabel(item.role)),
                  for (final r in requests) RequestCard(key: ValueKey(r.id), store: store, request: r),
                ],
              ),
            ),
            Composer(
              hint: 'Mensagem para o agente',
              onSend: (text) => _send(item, text),
              onStop: item.running ? () => store.api.post('/items/${item.id}/stop') : null,
            ),
          ],
        ),
      );
    },
  );
}
