import 'package:material_ui/material_ui.dart';

import '../api.dart';
import '../labels.dart';
import '../models.dart';
import '../store.dart';
import 'common.dart';
import 'theme.dart';

class _Card extends StatelessWidget {
  const _Card({required this.highlight, required this.children});
  final bool highlight;
  final List<Widget> children;

  @override
  Widget build(BuildContext context) {
    final p = Palette.of(context);
    return Container(
      padding: const EdgeInsets.all(16),
      decoration: BoxDecoration(
        color: highlight ? p.waitBg : Theme.of(context).colorScheme.surface,
        border: Border.all(color: highlight ? p.waitLine : p.line),
        borderRadius: BorderRadius.circular(16),
      ),
      child: Column(crossAxisAlignment: CrossAxisAlignment.start, spacing: 12, children: children),
    );
  }
}

/// Um pedido do agente, com tudo o que é preciso para decidir e responder.
class RequestCard extends StatefulWidget {
  const RequestCard({super.key, required this.store, required this.request, this.onOpen});
  final Store store;
  final AgentRequest request;

  /// Abre a tarefa; ausente quando ela já está aberta.
  final VoidCallback? onOpen;

  @override
  State<RequestCard> createState() => _RequestCardState();
}

class _RequestCardState extends State<RequestCard> with Busy {
  final _note = TextEditingController();
  final _picked = <String, Set<String>>{};
  final _custom = <String, TextEditingController>{};

  AgentRequest get _r => widget.request;
  List<Json> get _questions => ((_r.payload['questions'] as List?) ?? const []).cast<Json>();

  @override
  void dispose() {
    _note.dispose();
    for (final c in _custom.values) {
      c.dispose();
    }
    super.dispose();
  }

  Future<void> _answer(Json body) => run(() => widget.store.answer(_r, body));

  String _answerOf(Json q) {
    final key = q['question'] as String;
    return [...?_picked[key], _custom[key]?.text.trim() ?? ''].where((s) => s.isNotEmpty).join(', ');
  }

  void _toggle(Json q, String label, bool on) => setState(() {
    final set = _picked.putIfAbsent(q['question'] as String, () => {});
    if (q['multiSelect'] != true) set.clear();
    on ? set.add(label) : set.remove(label);
  });

  List<Widget> _question(BuildContext context) => [
    for (final q in _questions) ...[
      Text(q['question'] as String, style: const TextStyle(fontWeight: FontWeight.w600)),
      for (final o in (q['options'] as List).cast<Json>())
        CheckboxListTile(
          contentPadding: EdgeInsets.zero,
          controlAffinity: ListTileControlAffinity.leading,
          checkboxShape: q['multiSelect'] == true ? null : const CircleBorder(),
          value: _picked[q['question']]?.contains(o['label']) ?? false,
          onChanged: (on) => _toggle(q, o['label'] as String, on ?? false),
          title: Text(o['label'] as String),
          subtitle: (o['description'] as String? ?? '').isEmpty ? null : Text(o['description'] as String),
        ),
      TextField(
        controller: _custom.putIfAbsent(q['question'] as String, TextEditingController.new),
        minLines: 1,
        maxLines: 4,
        onChanged: (_) => setState(() {}),
        decoration: const InputDecoration(hintText: 'Outra resposta ou observação'),
      ),
    ],
    FilledButton(
      onPressed: busy || _questions.any((q) => _answerOf(q).isEmpty)
          ? null
          : () => _answer({
              'answers': {for (final q in _questions) q['question'] as String: _answerOf(q)},
            }),
      child: const Text('Responder'),
    ),
  ];

  List<Widget> _permission(BuildContext context) {
    final tool = _r.payload['tool'] as String;
    final input = (_r.payload['input'] as Json?) ?? const {};
    final reason = _r.payload['reason'] as String?;
    return [
      Text(
        (_r.payload['title'] as String?) ?? 'O agente quer usar $tool',
        style: const TextStyle(fontWeight: FontWeight.w600),
      ),
      if (tool == 'Bash' && input['description'] is String) Text(input['description'] as String),
      if (reason != null && reason.isNotEmpty) Text(reason, style: TextStyle(color: Palette.of(context).soft)),
      CodeBlock(toolInput(tool, input)),
      TextField(
        controller: _note,
        decoration: const InputDecoration(hintText: 'Se for negar, diga o que fazer (opcional)'),
      ),
      Wrap(
        spacing: 8,
        runSpacing: 4,
        children: [
          FilledButton(onPressed: busy ? null : () => _answer({'behavior': 'allow'}), child: const Text('Permitir')),
          OutlinedButton(
            onPressed: busy ? null : () => _answer({'behavior': 'deny', 'message': _note.text.trim()}),
            child: Text('Negar', style: TextStyle(color: Palette.of(context).bad)),
          ),
          if (_r.payload['canAlways'] == true)
            TextButton(
              onPressed: busy ? null : () => _answer({'behavior': 'allow', 'always': true}),
              child: const Text('Permitir ações como esta até o fim do turno'),
            ),
        ],
      ),
    ];
  }

  List<Widget> _plan(BuildContext context) => [
    const Text('O plano está pronto. Posso desenvolver assim?', style: TextStyle(fontWeight: FontWeight.w600)),
    AgentMarkdown(_r.payload['plan'] as String),
    TextField(
      controller: _note,
      minLines: 1,
      maxLines: 5,
      onChanged: (_) => setState(() {}),
      decoration: const InputDecoration(hintText: 'Observações ou o que mudar'),
    ),
    Wrap(
      spacing: 8,
      children: [
        FilledButton(
          onPressed: busy ? null : () => _answer({'behavior': 'allow', 'message': _note.text.trim()}),
          child: const Text('Aprovar plano'),
        ),
        OutlinedButton(
          onPressed: busy || _note.text.trim().isEmpty
              ? null
              : () => _answer({'behavior': 'deny', 'message': _note.text.trim()}),
          child: const Text('Pedir mudanças'),
        ),
      ],
    ),
  ];

  List<Widget> _notice(BuildContext context) => [
    Text(switch (_r.kind) {
      'failure' => 'O agente falhou: ${_r.payload['error']}',
      'comment' => 'O PR #${_r.payload['number']} recebeu comentários.',
      _ when _r.payload['ready'] == true => 'O fluxo terminou. Confira as alterações e envie pelo painel.',
      _ => 'O agente terminou e espera sua próxima mensagem.',
    }, style: _r.kind == 'failure' ? TextStyle(color: Palette.of(context).bad) : null),
    OutlinedButton(onPressed: busy ? null : () => _answer(const {}), child: const Text('Dispensar')),
  ];

  @override
  Widget build(BuildContext context) => _Card(
    highlight: _r.blocking,
    children: [
      if (widget.onOpen != null)
        InkWell(
          onTap: widget.onOpen,
          child: Text('${_r.project}: ${_r.itemTitle}', style: TextStyle(color: Theme.of(context).colorScheme.primary)),
        ),
      ...switch (_r.kind) {
        'question' => _question(context),
        'permission' => _permission(context),
        'plan' => _plan(context),
        _ => _notice(context),
      },
      failureText(context),
    ],
  );
}

/// Uma proposta do Assistente, com todos os campos à vista.
class ProposalCard extends StatefulWidget {
  const ProposalCard({super.key, required this.store, required this.proposal, required this.blocked});
  final Store store;
  final Proposal proposal;

  /// Há uma proposta anterior, e as ações seguem a ordem.
  final bool blocked;

  @override
  State<ProposalCard> createState() => _ProposalCardState();
}

class _ProposalCardState extends State<ProposalCard> with Busy {
  final _note = TextEditingController();

  @override
  void dispose() {
    _note.dispose();
    super.dispose();
  }

  Future<void> _decide(bool approve) => run(() => widget.store.decide(widget.proposal, approve, _note.text.trim()));

  @override
  Widget build(BuildContext context) {
    final p = Palette.of(context);
    final a = widget.proposal;
    return _Card(
      highlight: a.open,
      children: [
        Text(actionTitle(a), style: const TextStyle(fontWeight: FontWeight.w600)),
        Text(
          actionState[a.state] ?? a.state,
          style: TextStyle(color: a.open ? p.wait : (a.state == 'failed' ? p.bad : p.soft), fontSize: 12.5),
        ),
        for (final (label, value) in actionFields(a))
          Text.rich(
            TextSpan(
              children: [
                TextSpan(
                  text: '$label: ',
                  style: TextStyle(color: p.soft),
                ),
                TextSpan(text: value),
              ],
            ),
          ),
        if (a.result.isNotEmpty) Text(a.result, style: a.state == 'failed' ? TextStyle(color: p.bad) : null),
        if (a.open) ...[
          for (final w in actionWarnings(a)) Text(w, style: TextStyle(color: p.wait)),
          if (widget.blocked)
            Text('Responda à proposta anterior primeiro.', style: TextStyle(color: p.soft))
          else ...[
            TextField(
              controller: _note,
              decoration: const InputDecoration(hintText: 'Se for recusar, diga o que mudar (opcional)'),
            ),
            Wrap(
              spacing: 8,
              children: [
                FilledButton(onPressed: busy ? null : () => _decide(true), child: const Text('Confirmar')),
                OutlinedButton(onPressed: busy ? null : () => _decide(false), child: const Text('Recusar')),
              ],
            ),
          ],
          failureText(context),
        ],
      ],
    );
  }
}
