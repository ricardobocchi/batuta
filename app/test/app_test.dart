import 'dart:async';
import 'dart:convert';

import 'package:batuta/api.dart';
import 'package:batuta/labels.dart';
import 'package:batuta/main.dart';
import 'package:batuta/models.dart';
import 'package:batuta/push.dart';
import 'package:batuta/store.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:material_ui/material_ui.dart';

class MemorySession implements SessionStorage {
  (String, String)? saved;
  @override
  Future<(String, String)?> read() async => saved;
  @override
  Future<void> write(String server, String token) async => saved = (server, token);
  @override
  Future<void> clear() async => saved = null;
}

/// Um servidor mínimo, com as respostas no formato da API.
class FakeServer {
  final sent = <(String, Json)>[];
  final _streams = <StreamController<List<int>>>[];
  int get listeners => _streams.where((s) => s.hasListener).length;
  bool expired = false;
  List<Json> requests = [
    {
      'id': 'r1',
      'itemId': 1,
      'itemTitle': 'Carrinho',
      'projectName': 'Loja',
      'kind': 'permission',
      'payload': {
        'tool': 'Bash',
        'input': {'command': 'npm test', 'timeout': 5},
        'canAlways': false,
      },
    },
  ];

  void push(Json change) {
    for (final s in _streams) {
      s.add(utf8.encode('data: ${jsonEncode(change)}\n\n'));
    }
  }

  Api connect(Uri server, String? token) => Api(server, token: token, client: MockClient.streaming(_handle));

  Future<http.StreamedResponse> _handle(http.BaseRequest request, http.ByteStream body) async {
    http.StreamedResponse reply(Object? data, [int status = 200]) => http.StreamedResponse(
      Stream.value(utf8.encode(jsonEncode(data))),
      status,
      headers: {'content-type': 'application/json'},
    );
    final path = request.url.path.replaceFirst('/api', '');
    final text = await body.bytesToString();
    if (request.method == 'POST') sent.add((path, jsonDecode(text) as Json));
    if (path == '/login') {
      final code = sent.last.$2['code'];
      return code == ''
          ? reply({'needsCode': true})
          : reply({
              'token': 't1',
              'user': {'setupRequired': false},
            });
    }
    if (expired || request.headers['Authorization'] != 'Bearer t1') return reply({'error': 'sessão expirada'}, 401);
    if (path == '/stream') {
      final s = StreamController<List<int>>();
      _streams.add(s);
      s.add(utf8.encode('event: ready\ndata: {}\n\n'));
      return http.StreamedResponse(s.stream, 200);
    }
    if (path.endsWith('/answer')) requests = [];
    return reply(switch (path) {
      '/items' => [
        {
          'id': 1,
          'projectId': 1,
          'projectName': 'Loja',
          'title': 'Carrinho',
          'description': '',
          'status': 'in_progress',
          'running': true,
          'waiting': requests.isNotEmpty,
          'role': 'develop',
          'flowState': 'running',
          'alert': '',
        },
      ],
      '/requests' => requests,
      '/projects' => [
        {'id': 1, 'runnerId': 1},
      ],
      '/runners' => [
        {
          'id': 1,
          'online': true,
          'revoked': false,
          'profiles': ['claude-account'],
        },
      ],
      '/assistant' => {'turn': null, 'messages': <Json>[], 'actions': <Json>[]},
      '/items/1/messages' when request.method == 'GET' => [
        {'id': 1, 'role': 'user', 'body': 'Faça o carrinho', 'actor': 'root', 'createdAt': '2026-12-31T20:00:00Z'},
      ],
      '/items/1' => {
        'lastRun': {'profile': 'claude-account'},
      },
      _ => null,
    });
  }
}

void expectSent(FakeServer server, (String, Json) want) {
  expect(server.sent.last.$1, want.$1);
  expect(server.sent.last.$2, want.$2);
}

void main() {
  test('o endereço exige HTTPS e ignora o caminho', () {
    expect(parseServer(' batuta.exemplo.com/x ', allowHttp: false).toString(), 'https://batuta.exemplo.com');
    expect(parseServer('https://b.com:8443', allowHttp: false).port, 8443);
    expect(() => parseServer('http://b.com', allowHttp: false), throwsFormatException);
    expect(() => parseServer('ftp://b.com'), throwsFormatException);
    expect(() => parseServer(''), throwsFormatException);
  });

  test('o resultado é ligado à chamada, e um corpo cortado não quebra a tela', () {
    Message m(int id, String role, String body) =>
        Message({'id': id, 'role': role, 'body': body, 'createdAt': '2026-12-31T20:00:00Z'});
    final entries = toEntries([
      m(1, 'tool', '{"tool":"Bash","input":{"command":"ls"},"id":"a"}'),
      m(2, 'output', '{"id":"a","text":"x","error":true,"ms":1}'),
      m(3, 'tool', '{"tool":"Ba'),
      m(4, 'output', '{"id":"perdido"}'),
    ]);
    expect(entries, hasLength(2));
    expect(entries.first.output?['error'], true);
    expect(describeCall(entries.first.call), ('Bash', 'ls'));
    expect(describeCall(entries.last.call).$1, 'Ferramenta');
  });

  test('o pedido mostra também as opções do comando', () {
    expect(
      toolInput('Bash', {'command': 'ls', 'dangerouslyDisableSandbox': true}),
      contains('dangerouslyDisableSandbox'),
    );
  });

  testWidgets('registra o aparelho e a notificação tocada abre as pendências', (tester) async {
    final messenger = tester.binding.defaultBinaryMessenger;
    const plugin = MethodChannel('plugins.flutter.io/push_notification_plugin');
    const native = MethodChannel('batuta/push');
    var tapped = false;
    messenger.setMockMethodCallHandler(native, (call) async => call.method == 'prepare' || tapped);
    messenger.setMockMethodCallHandler(plugin, (call) async {
      if (call.method != 'register') return null;
      final reply = {'status': 'success', 'message': 'fcm-1', 'data': null};
      await messenger.handlePlatformMessage(
        plugin.name,
        plugin.codec.encodeMethodCall(MethodCall('register', reply)),
        (_) {},
      );
      return null;
    });
    final server = FakeServer();
    final store = Store(MemorySession()..saved = ('https://batuta.exemplo.com', 't1'), connect: server.connect);
    final push = Push(store, ios: false);
    await tester.pumpWidget(BatutaApp(store: store, push: push));
    await store.start();
    await tester.pump(const Duration(milliseconds: 50));
    expect(server.sent, hasLength(1));
    expect(server.sent.single.$1, '/me/push');
    expect(server.sent.single.$2, containsPair('token', 'fcm-1'));

    await tester.tap(find.text('Tarefas'));
    await tester.pumpAndSettle();
    await push.checkTap();
    expect(store.tab, 1, reason: 'abrir pelo ícone mantém a tela');
    tapped = true;
    await push.checkTap();
    expect(store.tab, 0);

    await store.signOut();
    await tester.pumpWidget(const SizedBox());
    store.dispose();
  });

  testWidgets('entra com duas etapas, permite um comando e fala com o agente', (tester) async {
    final server = FakeServer();
    final session = MemorySession();
    final store = Store(session, connect: server.connect);
    await store.start();
    await tester.pumpWidget(BatutaApp(store: store));
    await tester.pumpAndSettle();

    final fields = find.byType(TextField);
    await tester.enterText(fields.at(0), 'batuta.exemplo.com');
    await tester.enterText(fields.at(1), 'root');
    await tester.enterText(fields.at(2), 'senha');
    await tester.tap(find.text('Entrar'));
    await tester.pumpAndSettle();
    await tester.enterText(find.byType(TextField).at(3), '123456');
    await tester.ensureVisible(find.text('Entrar'));
    await tester.tap(find.text('Entrar'));
    await tester.pumpAndSettle();
    expect(session.saved, ('https://batuta.exemplo.com', 't1'));

    expect(find.textContaining('npm test'), findsOneWidget);
    await tester.tap(find.text('Permitir'));
    await tester.pumpAndSettle();
    expectSent(server, ('/requests/r1/answer', {'behavior': 'allow'}));
    expect(find.textContaining('Nada esperando você'), findsOneWidget);

    await tester.tap(find.text('Tarefas'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Carrinho'));
    await tester.pump();
    await tester.pump(const Duration(seconds: 1));
    expect(find.text('Faça o carrinho'), findsOneWidget);
    server.push({
      'topic': 'live',
      'itemId': 1,
      'live': {'kind': 'text', 'text': 'Escrevendo os testes'},
    });
    await tester.pump();
    await tester.pump();
    expect(find.text('Escrevendo os testes'), findsOneWidget);
    await tester.enterText(find.byType(TextField), 'Use TypeScript');
    await tester.tap(find.byTooltip('Enviar'));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 200));
    expectSent(server, ('/items/1/messages', {'text': 'Use TypeScript', 'profile': 'claude-account'}));

    expect(server.listeners, 1);
    store.setActive(false); // segundo plano
    await tester.pump();
    expect(server.listeners, 0);
    store.setActive(true);
    await tester.pump(const Duration(seconds: 1));

    server.expired = true; // sessão encerrada em outro aparelho
    server.push({'topic': 'items', 'itemId': 1});
    await tester.pumpAndSettle();
    expect(find.text('Entrar'), findsOneWidget);
    expect(session.saved, isNull);
  });
}
