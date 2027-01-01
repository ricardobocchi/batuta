import 'package:material_ui/material_ui.dart';

import '../labels.dart';
import '../models.dart';
import '../store.dart';
import 'common.dart';
import 'request_card.dart';
import 'task.dart';
import 'theme.dart';

class HomeScreen extends StatefulWidget {
  const HomeScreen({super.key, required this.store});
  final Store store;

  @override
  State<HomeScreen> createState() => _HomeScreenState();
}

class _HomeScreenState extends State<HomeScreen> {
  void _open(int id) => Navigator.of(context).push(
    MaterialPageRoute<void>(
      builder: (_) => TaskScreen(store: widget.store, id: id),
    ),
  );

  Future<void> _signOut() async {
    final sure = await showDialog<bool>(
      context: context,
      builder: (context) => AlertDialog(
        title: const Text('Sair do Batuta?'),
        content: Text(widget.store.server),
        actions: [
          TextButton(onPressed: () => Navigator.pop(context, false), child: const Text('Cancelar')),
          FilledButton(onPressed: () => Navigator.pop(context, true), child: const Text('Sair')),
        ],
      ),
    );
    if (sure ?? false) await widget.store.signOut();
  }

  @override
  Widget build(BuildContext context) {
    final store = widget.store;
    final pending = store.pending;
    final inbox = Badge(isLabelVisible: pending > 0, label: Text('$pending'), child: const Icon(Icons.inbox_outlined));
    return Scaffold(
      appBar: AppBar(
        title: Text(const ['Pendências', 'Tarefas', 'Assistente'][store.tab]),
        actions: [IconButton(tooltip: 'Sair', onPressed: _signOut, icon: const Icon(Icons.logout))],
      ),
      body: Column(
        children: [
          if (!store.online && store.loaded)
            Semantics(
              liveRegion: true,
              child: Container(
                width: double.infinity,
                color: Palette.of(context).waitBg,
                padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 8),
                child: const Text('Sem conexão. Tentando de novo…'),
              ),
            ),
          Expanded(
            child: !store.loaded
                ? Center(
                    child: store.online
                        ? const CircularProgressIndicator()
                        : const Text('Sem conexão com o servidor. Tentando…'),
                  )
                : switch (store.tab) {
                    0 => _Inbox(store: store, onOpen: _open),
                    1 => _Tasks(store: store, onOpen: _open),
                    _ => _Assistant(store: store),
                  },
          ),
        ],
      ),
      bottomNavigationBar: NavigationBar(
        selectedIndex: store.tab,
        onDestinationSelected: store.showTab,
        destinations: [
          NavigationDestination(icon: inbox, label: 'Pendências'),
          const NavigationDestination(icon: Icon(Icons.checklist), label: 'Tarefas'),
          const NavigationDestination(icon: Icon(Icons.smart_toy_outlined), label: 'Assistente'),
        ],
      ),
    );
  }
}

class _Inbox extends StatelessWidget {
  const _Inbox({required this.store, required this.onOpen});
  final Store store;
  final void Function(int id) onOpen;

  @override
  Widget build(BuildContext context) {
    final proposals = store.proposals;
    final requests = [...store.blocking, ...store.requests.where((r) => !r.blocking)];
    final cards = [
      for (final (i, a) in proposals.indexed)
        ProposalCard(key: ValueKey('a${a.id}'), store: store, proposal: a, blocked: i > 0),
      for (final r in requests)
        RequestCard(key: ValueKey(r.id), store: store, request: r, onOpen: () => onOpen(r.itemId)),
    ];
    return RefreshIndicator(
      onRefresh: store.refresh,
      child: cards.isEmpty
          ? ListView(
              padding: const EdgeInsets.all(24),
              children: const [Text('Nada esperando você. Perguntas e pedidos de permissão aparecem aqui.')],
            )
          : ListView.separated(
              padding: const EdgeInsets.all(16),
              itemCount: cards.length,
              separatorBuilder: (_, _) => const SizedBox(height: 12),
              itemBuilder: (_, i) => cards[i],
            ),
    );
  }
}

class _Tasks extends StatelessWidget {
  const _Tasks({required this.store, required this.onOpen});
  final Store store;
  final void Function(int id) onOpen;

  /// Primeiro quem espera o usuário, depois quem trabalha.
  static int _order(Item i) => i.waiting ? 0 : (i.running ? 1 : 2);

  @override
  Widget build(BuildContext context) {
    final active = store.items.where((i) => _order(i) < 2).toList()..sort((a, b) => _order(a) - _order(b));
    final groups = [
      ('Agora', active),
      for (final s in statusLabel.entries)
        (s.value, store.items.where((i) => i.status == s.key && _order(i) == 2).toList()),
    ].where((g) => g.$2.isNotEmpty);
    final p = Palette.of(context);
    return RefreshIndicator(
      onRefresh: store.refresh,
      child: ListView(
        children: [
          if (groups.isEmpty)
            const Padding(padding: EdgeInsets.all(24), child: Text('Nenhuma tarefa. Peça uma ao Assistente.')),
          for (final (title, items) in groups) ...[
            Padding(
              padding: const EdgeInsets.fromLTRB(16, 20, 16, 4),
              child: Text(
                title,
                style: TextStyle(color: p.soft, fontWeight: FontWeight.w600),
              ),
            ),
            for (final i in items)
              ListTile(
                title: Text(i.title),
                subtitle: switch (itemState(i)) {
                  (final label, final tone) => Text.rich(
                    TextSpan(
                      children: [
                        TextSpan(text: '${i.project}, '),
                        TextSpan(
                          text: label,
                          style: TextStyle(color: p.tone(tone)),
                        ),
                      ],
                    ),
                  ),
                  null => Text(i.project),
                },
                trailing: const Icon(Icons.chevron_right),
                onTap: () => onOpen(i.id),
              ),
          ],
        ],
      ),
    );
  }
}

class _Assistant extends StatelessWidget {
  const _Assistant({required this.store});
  final Store store;

  @override
  Widget build(BuildContext context) {
    final open = store.proposals;
    final timeline = <(DateTime, Widget)>[
      for (final m in store.assistant)
        (m.createdAt, EntryView(key: ValueKey(m.id), entry: toEntries([m]).firstOrNull ?? Entry(m))),
      for (final a in store.actions)
        (
          a.createdAt,
          ProposalCard(
            key: ValueKey('a${a.id}'),
            store: store,
            proposal: a,
            blocked: open.isNotEmpty && a.id != open.first.id,
          ),
        ),
    ]..sort((a, b) => a.$1.compareTo(b.$1));
    final error = store.turn?['error'] as String?;
    return Column(
      children: [
        Expanded(
          child: ChatList(
            children: [
              if (timeline.isEmpty) const Text('Peça para criar tarefas, iniciar agentes ou tirar dúvidas.'),
              for (final t in timeline) t.$2,
              if (store.assistantRunning)
                WorkingNow(live: store.live[0], label: 'Trabalhando')
              else if (error != null && error.isNotEmpty)
                Text(error, style: TextStyle(color: Palette.of(context).bad)),
            ],
          ),
        ),
        Composer(
          hint: 'O que você precisa?',
          onSend: store.askAssistant,
          onStop: store.assistantRunning ? () => store.api.post('/assistant/stop') : null,
        ),
      ],
    );
  }
}
