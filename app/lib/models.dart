import 'dart:convert';

import 'api.dart';

class Item {
  Item(Json j)
    : id = j['id'] as int,
      projectId = j['projectId'] as int,
      project = j['projectName'] as String,
      title = j['title'] as String,
      description = j['description'] as String,
      status = j['status'] as String,
      running = j['running'] as bool,
      waiting = j['waiting'] as bool,
      role = j['role'] as String,
      flowState = j['flowState'] as String,
      alert = j['alert'] as String;

  final int id, projectId;
  final String project, title, description, status, role, flowState, alert;
  final bool running, waiting;
}

class AgentRequest {
  AgentRequest(Json j)
    : id = j['id'] as String,
      itemId = j['itemId'] as int,
      itemTitle = j['itemTitle'] as String,
      project = j['projectName'] as String,
      kind = j['kind'] as String,
      payload = (j['payload'] as Json?) ?? const {};

  final String id, itemTitle, project, kind;
  final int itemId;
  final Json payload;

  /// O agente fica parado até a resposta.
  bool get blocking => const ['question', 'permission', 'plan'].contains(kind);
}

/// Uma proposta do Assistente, que só acontece com a confirmação do usuário.
class Proposal {
  Proposal(Json j)
    : id = j['id'] as int,
      kind = j['kind'] as String,
      args = j['args'] as Json,
      state = j['state'] as String,
      result = j['result'] as String,
      createdAt = DateTime.parse(j['createdAt'] as String);

  final int id;
  final String kind, state, result;
  final Json args;
  final DateTime createdAt;
  bool get open => state == 'open';
}

class Message {
  Message(Json j)
    : id = j['id'] as int,
      role = j['role'] as String,
      body = j['body'] as String,
      actor = (j['actor'] as String?) ?? '',
      createdAt = DateTime.parse(j['createdAt'] as String);

  final int id;
  final String role, body, actor;
  final DateTime createdAt;
}

/// Uma mensagem pronta para a tela. Nas ferramentas, com o resultado ligado à chamada.
class Entry {
  Entry(this.message, [this.call]);
  final Message message;
  final Json? call;
  Json? output;
}

Json? _tryJson(String s) {
  try {
    return jsonDecode(s) as Json;
  } on Object {
    return null; // mensagens antigas podem ter o corpo cortado
  }
}

List<Entry> toEntries(List<Message> messages) {
  final calls = <String, Entry>{};
  final out = <Entry>[];
  for (final m in messages) {
    if (m.role == 'output') {
      final o = _tryJson(m.body);
      calls[o?['id']]?.output = o;
      continue;
    }
    final entry = Entry(m, m.role == 'tool' ? _tryJson(m.body) : null);
    if (entry.call?['id'] case final String id) calls[id] = entry;
    out.add(entry);
  }
  return out;
}

/// O que o agente está escrevendo agora.
class Live {
  const Live(this.kind, this.text);
  final String kind, text;
}
