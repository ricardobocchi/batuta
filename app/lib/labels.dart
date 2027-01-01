import 'dart:convert';

import 'api.dart';
import 'models.dart';

const statusLabel = {
  'in_progress': 'Em andamento',
  'review': 'Em revisão',
  'todo': 'A fazer',
  'backlog': 'Backlog',
  'done': 'Concluído',
};

const _working = {'plan': 'Planejando', 'develop': 'Desenvolvendo', 'test': 'Testando', 'review': 'Revisando'};
String workingLabel(String role) => _working[role] ?? 'Agente trabalhando';

enum Tone { wait, run, bad, soft }

/// O estado da tarefa em uma frase; nulo quando não há nada acontecendo.
(String, Tone)? itemState(Item i) {
  if (i.waiting) return ('Esperando você', Tone.wait);
  if (i.running) return (workingLabel(i.role), Tone.run);
  if (i.flowState == 'running') return ('Fluxo esperando o runner', Tone.soft);
  if (i.flowState == 'paused') return ('Fluxo pausado', i.alert == 'failure' ? Tone.bad : Tone.soft);
  return switch (i.alert) {
    'failure' => ('Agente falhou', Tone.bad),
    'comment' => ('Comentário no PR', Tone.wait),
    'finished' => ('Agente terminou', Tone.soft),
    _ => null,
  };
}

const _panel = {
  'get_overview': 'Consultou projetos, runners e serviços de git',
  'list_tasks': 'Consultou as tarefas',
  'get_task': 'Leu uma tarefa',
  'list_pending': 'Consultou as pendências',
  'list_repositories': 'Consultou os repositórios',
  'create_task': 'Criou a tarefa',
  'update_task': 'Alterou a tarefa',
  'record_decision': 'Registrou a decisão',
};

/// Uma linha que diz o que a ferramenta faz.
(String, String) describeCall(Json? call) {
  if (call == null) return ('Ferramenta', 'conteúdo cortado');
  final tool = call['tool'] as String;
  final input = (call['input'] as Json?) ?? const {};
  String first(List<String> keys) {
    for (final k in keys) {
      if (input[k] case final String v when v.isNotEmpty) return v.split('\n').first;
    }
    return '';
  }

  final own = RegExp(r'^mcp__(?:board|panel)__(.+)$').firstMatch(tool)?.group(1);
  if (own != null) return (_panel[own] ?? 'Usou $own', first(['title', 'query']));
  final path = first(['file_path', 'notebook_path']).replaceFirst(RegExp(r'^.*/worktrees/[^/]+/[^/]+/'), '');
  return (tool, path.isNotEmpty ? path : first(['command', 'pattern', 'query', 'url', 'description', 'prompt']));
}

/// Tudo o que a ferramenta vai fazer, sem esconder nada: é o que o usuário aprova.
String toolInput(String tool, Json input) {
  const encoder = JsonEncoder.withIndent('  ');
  if (tool == 'Bash' && input['command'] is String) {
    final rest = Map.of(input)..removeWhere((k, _) => k == 'command' || k == 'description');
    return '${input['command']}${rest.isEmpty ? '' : '\n\n${encoder.convert(rest)}'}';
  }
  return encoder.convert(input);
}

const _preparing = {
  'create_task': 'Escrevendo uma tarefa',
  'update_task': 'Alterando uma tarefa',
  'record_decision': 'Registrando uma decisão',
  'submit_result': 'Escrevendo o resultado',
  'start_flow': 'Preparando a proposta de um fluxo',
  'Bash': 'Escrevendo um comando',
  'Write': 'Escrevendo um arquivo',
  'Edit': 'Escrevendo uma edição',
};
String liveLabel(Live? live, String fallback) => switch (live?.kind) {
  'thinking' => 'Pensando',
  'tool' =>
    _preparing[live!.text.replaceFirst(RegExp(r'^mcp__\w+?__'), '')] ??
        (live.text.startsWith('mcp__') ? 'Consultando o painel' : 'Preparando ${live.text}'),
  _ => fallback,
};

const _action = {
  'create_repository': 'Criar repositório',
  'clone_repository': 'Clonar repositório',
  'save_project': 'Gravar projeto',
  'start_flow': 'Iniciar fluxo de agentes',
};
String actionTitle(Proposal p) => _action[p.kind] ?? p.kind;
const actionState = {
  'open': 'Esperando sua confirmação',
  'running': 'Executando…',
  'done': 'Feito',
  'failed': 'Falhou',
  'denied': 'Recusado',
  'cancelled': 'Cancelado',
};

const _field = {
  'forge': 'Serviço',
  'repo': 'Repositório',
  'private': 'Privado',
  'description': 'Descrição',
  'path': 'Caminho',
  'protocol': 'Protocolo',
  'name': 'Nome',
  'projectId': 'Projeto',
  'runnerId': 'Runner',
  'repoPath': 'Caminho',
  'baseBranch': 'Branch base',
  'importIssues': 'Importar issues',
  'setupCommand': 'Comando de preparação',
  'testCommand': 'Comando de teste',
  'sandbox': 'Isolar em container',
  'sandboxImage': 'Imagem do container',
  'sandboxAutoApprove': 'Aprovar comandos no container',
  'archived': 'Arquivado',
  'taskId': 'Tarefa',
  'title': 'Título',
  'skip': 'Etapas puladas',
  'guidance': 'Orientação',
  'acceptEdits': 'Editar sem perguntar',
};
String _show(Object? v) => switch (v) {
  true => 'Sim',
  false => 'Não',
  final List<dynamic> l => l.isEmpty ? 'nenhuma' : l.join(', '),
  '' => '(vazio)',
  _ => '$v',
};

/// Todos os campos da proposta, sem esconder nenhum.
List<(String, String)> actionFields(Proposal p) => [
  for (final e in p.args.entries) (_field[e.key] ?? e.key, _show(e.value)),
];

List<String> actionWarnings(Proposal p) {
  bool has(String k) => p.args[k] is String && (p.args[k] as String).isNotEmpty;
  return [
    if (p.kind == 'create_repository' && p.args['private'] == false) 'O repositório será público.',
    if (has('setupCommand') || has('testCommand')) 'Os comandos vão rodar na máquina do runner sem pedir permissão.',
    if (p.args['sandbox'] == false) 'Os agentes vão rodar direto na máquina do runner, com o seu usuário.',
    if (p.args['sandboxAutoApprove'] == true) 'Os agentes não vão pedir permissão para rodar comandos no container.',
    if (p.args['acceptEdits'] == true) 'O desenvolvedor vai editar arquivos sem perguntar.',
  ];
}
