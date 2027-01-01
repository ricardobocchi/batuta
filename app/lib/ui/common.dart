import 'package:flutter_markdown_plus/flutter_markdown_plus.dart';
import 'package:material_ui/material_ui.dart';

import '../api.dart';
import '../labels.dart';
import '../models.dart';
import 'theme.dart';

class AgentMarkdown extends StatelessWidget {
  const AgentMarkdown(this.text, {super.key});
  final String text;

  @override
  Widget build(BuildContext context) => MarkdownBody(
    data: text,
    selectable: true,
    styleSheet: MarkdownStyleSheet.fromMaterialUiTheme(Theme.of(context)),
    // Uma imagem de fora revelaria a leitura, e dados, a outro servidor.
    imageBuilder: (uri, title, alt) => Text('[imagem: ${alt ?? uri}]'),
  );
}

class CodeBlock extends StatelessWidget {
  const CodeBlock(this.text, {super.key, this.color, this.maxHeight = 260});
  final String text;
  final Color? color;
  final double maxHeight;

  @override
  Widget build(BuildContext context) => Container(
    width: double.infinity,
    constraints: BoxConstraints(maxHeight: maxHeight),
    decoration: BoxDecoration(color: Palette.of(context).sunken, borderRadius: BorderRadius.circular(8)),
    child: SingleChildScrollView(
      padding: const EdgeInsets.all(12),
      child: SelectableText(
        text,
        style: TextStyle(fontFamily: 'monospace', fontSize: 12.5, height: 1.5, color: color),
      ),
    ),
  );
}

/// Executa uma ação da tela e guarda o erro para mostrar junto dela.
mixin Busy<T extends StatefulWidget> on State<T> {
  bool busy = false;
  String? failure;

  Future<bool> run(Future<void> Function() work) async {
    setState(() {
      busy = true;
      failure = null;
    });
    try {
      await work();
      return true;
    } on ApiException catch (e) {
      if (mounted) setState(() => failure = e.message);
    } on FormatException catch (e) {
      if (mounted) setState(() => failure = e.message);
    } finally {
      if (mounted) setState(() => busy = false);
    }
    return false;
  }

  Widget failureText(BuildContext context) => failure == null
      ? const SizedBox.shrink()
      : Padding(
          padding: const EdgeInsets.only(top: 8),
          child: Semantics(
            liveRegion: true,
            child: Text(failure!, style: TextStyle(color: Palette.of(context).bad)),
          ),
        );
}

/// O texto em andamento e o que está sendo feito.
class WorkingNow extends StatelessWidget {
  const WorkingNow({super.key, required this.live, required this.label});
  final Live? live;
  final String label;

  @override
  Widget build(BuildContext context) {
    final p = Palette.of(context);
    final text = live?.kind == 'tool' ? '' : live?.text ?? '';
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        if (text.isNotEmpty)
          Padding(
            padding: const EdgeInsets.only(bottom: 8),
            child: Text(
              text.length > 500 ? '…${text.substring(text.length - 500)}' : text,
              style: TextStyle(
                color: p.soft,
                fontStyle: live!.kind == 'thinking' ? FontStyle.italic : FontStyle.normal,
              ),
            ),
          ),
        Row(
          children: [
            SizedBox.square(dimension: 12, child: CircularProgressIndicator(strokeWidth: 2, color: p.run)),
            const SizedBox(width: 10),
            Flexible(
              child: Text('${liveLabel(live, label)}…', style: TextStyle(color: p.run)),
            ),
          ],
        ),
      ],
    );
  }
}

/// Mensagens de uma conversa, com a mais nova sempre à vista.
class EntryView extends StatelessWidget {
  const EntryView({super.key, required this.entry, this.running = false});
  final Entry entry;

  /// O agente ainda pode estar esperando o resultado.
  final bool running;

  @override
  Widget build(BuildContext context) {
    final p = Palette.of(context);
    final theme = Theme.of(context);
    final m = entry.message;
    switch (m.role) {
      case 'user':
        return Align(
          alignment: Alignment.centerRight,
          child: Container(
            margin: const EdgeInsets.only(left: 40),
            padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 10),
            decoration: BoxDecoration(
              color: theme.colorScheme.secondaryContainer,
              borderRadius: BorderRadius.circular(16),
            ),
            child: SelectableText(m.body),
          ),
        );
      case 'tool':
        final (name, detail) = describeCall(entry.call);
        final error = entry.output?['error'] == true;
        final output = (entry.output?['text'] as String?)?.trimRight() ?? '';
        final call = entry.call;
        return Theme(
          data: theme.copyWith(dividerColor: Colors.transparent),
          child: ExpansionTile(
            tilePadding: EdgeInsets.zero,
            childrenPadding: const EdgeInsets.only(bottom: 8),
            dense: true,
            visualDensity: VisualDensity.compact,
            title: Text.rich(
              TextSpan(
                children: [
                  TextSpan(
                    text: '$name  ',
                    style: TextStyle(fontWeight: FontWeight.w600, color: error ? p.bad : null),
                  ),
                  TextSpan(
                    text: detail,
                    style: TextStyle(color: p.soft, fontFamily: 'monospace', fontSize: 12),
                  ),
                ],
              ),
              maxLines: 2,
              overflow: TextOverflow.ellipsis,
            ),
            subtitle: switch ((error, output.isNotEmpty, running && entry.output == null && call?['id'] != null)) {
              (true, _, _) => Text('falhou', style: TextStyle(color: p.bad)),
              (_, true, _) => Text(
                output.split('\n').first,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: TextStyle(color: p.soft, fontSize: 12),
              ),
              (_, _, true) => Text('sem resultado ainda', style: TextStyle(color: p.soft, fontSize: 12)),
              _ => null,
            },
            children: [
              CodeBlock(
                call == null ? m.body : toolInput(call['tool'] as String, (call['input'] as Json?) ?? const {}),
              ),
              if (output.isNotEmpty) ...[const SizedBox(height: 8), CodeBlock(output, color: error ? p.bad : null)],
            ],
          ),
        );
      case 'thinking':
        return Text(
          m.body.replaceAll(RegExp('[*#`]'), ''),
          maxLines: 2,
          overflow: TextOverflow.ellipsis,
          style: TextStyle(color: p.soft, fontStyle: FontStyle.italic, fontSize: 12.5),
        );
      case 'system':
        return Text(m.body, style: TextStyle(color: p.soft, fontSize: 12.5));
      default:
        return AgentMarkdown(m.body);
    }
  }
}

/// Lista que começa no fim e acompanha o que chega, sem puxar quem está lendo acima.
class ChatList extends StatelessWidget {
  const ChatList({super.key, required this.children});
  final List<Widget> children;

  @override
  Widget build(BuildContext context) => ListView.separated(
    reverse: true,
    padding: const EdgeInsets.all(16),
    itemCount: children.length,
    separatorBuilder: (_, _) => const SizedBox(height: 14),
    itemBuilder: (_, i) => children[children.length - 1 - i],
  );
}

class Composer extends StatefulWidget {
  const Composer({super.key, required this.hint, required this.onSend, this.onStop});
  final String hint;
  final Future<void> Function(String text) onSend;

  /// Presente quando há algo para interromper.
  final Future<void> Function()? onStop;

  @override
  State<Composer> createState() => _ComposerState();
}

class _ComposerState extends State<Composer> with Busy {
  final _text = TextEditingController();

  @override
  void dispose() {
    _text.dispose();
    super.dispose();
  }

  Future<void> _send() async {
    final text = _text.text.trim();
    if (text.isEmpty) return;
    if (await run(() => widget.onSend(text)) && mounted) _text.clear();
  }

  @override
  Widget build(BuildContext context) => SafeArea(
    top: false,
    child: Padding(
      padding: const EdgeInsets.fromLTRB(12, 8, 12, 12),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            crossAxisAlignment: CrossAxisAlignment.end,
            children: [
              Expanded(
                child: TextField(
                  controller: _text,
                  minLines: 1,
                  maxLines: 5,
                  textCapitalization: TextCapitalization.sentences,
                  decoration: InputDecoration(hintText: widget.hint),
                ),
              ),
              if (widget.onStop != null)
                IconButton(
                  tooltip: 'Interromper',
                  color: Palette.of(context).bad,
                  onPressed: busy ? null : () => run(widget.onStop!),
                  icon: const Icon(Icons.stop_circle_outlined),
                ),
              IconButton.filled(
                tooltip: 'Enviar',
                onPressed: busy ? null : _send,
                icon: const Icon(Icons.arrow_upward),
              ),
            ],
          ),
          failureText(context),
        ],
      ),
    ),
  );
}
