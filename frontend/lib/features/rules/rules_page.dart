import 'dart:math' as math;

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../../core/backend/controller.dart';
import '../../core/backend/models.dart';
import '../../core/protocol/protocol.dart';
import '../../design/components.dart';
import '../../design/theme.dart';
import '../overview/site_check.dart' show siteHost;
import '../../design/icons.dart';

/// A spreadsheet runs a cell that starts like a formula.
String csvCell(String text) =>
    RegExp(r'^[=+\-@\t\r]').hasMatch(text) ? "'$text" : text;

class RulesPage extends StatefulWidget {
  const RulesPage({super.key, required this.controller});

  final BackendController controller;

  @override
  State<RulesPage> createState() => _RulesPageState();
}

class _RulesPageState extends State<RulesPage> {
  static const pageSize = 50;
  String query = '', filter = 'ALL';
  int page = 0;
  final selected = <String>{};
  final quickDomain = TextEditingController();
  String quickAction = 'BLOCK';

  // Domain rule tester state
  final testDomainController = TextEditingController();
  String? testResult;
  bool showSimulator = false;

  @override
  void dispose() {
    quickDomain.dispose();
    testDomainController.dispose();
    super.dispose();
  }

  void _runDomainTest(List<RuleRecord> rules) {
    final input = testDomainController.text.trim().toLowerCase();
    if (input.isEmpty) {
      setState(() => testResult = null);
      return;
    }

    // Evaluate against active custom rules
    RuleRecord? matchingRule;
    for (final r in rules) {
      if (!r.enabled) continue;
      final d = r.domain.toLowerCase();
      if (r.scope == 'EXACT') {
        if (input == d) {
          matchingRule = r;
          break;
        }
      } else {
        // SUBDOMAINS wildcard match
        if (input == d || input.endsWith('.$d')) {
          matchingRule = r;
          break;
        }
      }
    }

    setState(() {
      if (matchingRule != null) {
        testResult =
            '${matchingRule.action == "BLOCK" ? "Blocked" : "Allowed"} by rule "${matchingRule.scope == "SUBDOMAINS" ? "*." : ""}${matchingRule.domain}" (${matchingRule.action} · ${matchingRule.scope})';
      } else {
        testResult =
            'No custom rule matches "$input". Category filtering is not checked here.';
      }
    });
  }

  Future<void> edit([
    RuleRecord? rule,
    String? initialDomain,
    String? initialScope,
  ]) async {
    final data = await showDialog<Json>(
      context: context,
      builder: (context) => _RuleDialog(
        controller: widget.controller,
        rule: rule,
        initialDomain: initialDomain,
        initialScope: initialScope,
      ),
    );
    if (data == null || !mounted) return;
    await backendAction(
      context,
      widget.controller,
      rule == null ? 'rules.add' : 'rules.update',
      data,
      success: 'Rule saved.',
      elevatedCli: rule == null
          ? [
              '--scope',
              data['match_scope'] as String,
              '--action',
              data['action'] as String,
              'rules',
              'add',
              data['domain'] as String,
            ]
          : null,
    );
  }

  Future<void> quickAdd() async {
    final value = siteHost(quickDomain.text);
    if (value == null) {
      if (quickDomain.text.trim().isEmpty) {
        await edit();
      } else {
        notice(context, 'Enter a website such as example.com.');
      }
      return;
    }
    final block = quickAction == 'BLOCK';
    final added = await backendAction(
      context,
      widget.controller,
      'rules.add',
      {
        'domain': value,
        'match_scope': 'SUBDOMAINS',
        'action': quickAction,
        'category': 'custom',
        'enabled': true,
      },
      success: block ? '$value is now blocked.' : '$value is now allowed.',
      elevatedCli: [
        '--scope',
        'SUBDOMAINS',
        '--action',
        quickAction,
        'rules',
        'add',
        value,
      ],
      confirm: block
          ? null
          : (
              'Always allow $value?',
              'It will open even if a category blocks it. Windows will ask for administrator approval.',
            ),
    );
    if (added && mounted) quickDomain.clear();
  }

  Future<void> remove(List<RuleRecord> records) async {
    if (records.length > 50) {
      notice(context, 'Select at most 50 rules per deletion batch.');
      return;
    }
    if (!await confirmAction(
      context,
      'Delete ${records.length} rule${records.length == 1 ? '' : 's'}?',
      'Only these selected custom rules will be removed from your local policy. Each deletion is separately committed.',
    )) {
      return;
    }
    if (!mounted) return;
    var completed = 0;
    BackendException? stoppedBy;
    for (final rule in records) {
      try {
        await widget.controller.mutate('rules.delete', {'id': rule.id});
        completed++;
        if (mounted) setState(() => selected.remove(rule.id));
      } on BackendException catch (e) {
        stoppedBy = e;
        break;
      }
    }
    if (!mounted) return;
    if (stoppedBy != null) {
      notice(
        context,
        '$completed of ${records.length} deletions committed. ${stoppedBy.message}',
      );
    } else {
      setState(() => selected.clear());
      notice(context, '$completed rule${completed == 1 ? '' : 's'} deleted.');
    }
  }

  Future<void> setStatusForSelected(
    List<RuleRecord> records,
    bool enable,
  ) async {
    if (!mounted) return;
    var completed = 0;
    BackendException? stoppedBy;
    for (final rule in records) {
      if (rule.enabled == enable) continue;
      try {
        await widget.controller.mutate(
          'rules.update',
          rule.replacement(enable),
        );
        completed++;
      } on BackendException catch (e) {
        stoppedBy = e;
        break;
      }
    }
    if (!mounted) return;
    if (stoppedBy != null) {
      notice(
        context,
        '$completed rules updated. Stopped: ${stoppedBy.message}',
      );
    } else {
      notice(
        context,
        '$completed rule${completed == 1 ? '' : 's'} ${enable ? 'enabled' : 'disabled'}.',
      );
    }
  }

  void exportCsv(List<RuleRecord> rules) {
    final buffer = StringBuffer(
      'domain,match_scope,action,category,notes,created_at,enabled\n',
    );
    for (final r in rules) {
      buffer.writeln(
        '${r.domain},${r.scope},${r.action},${r.category},"${csvCell(r.notes).replaceAll('"', '""')}",${r.createdAt},${r.enabled}',
      );
    }
    Clipboard.setData(ClipboardData(text: buffer.toString()));
    notice(
      context,
      'Exported ${rules.length} custom rules to clipboard (CSV format).',
    );
  }

  Future<void> showImportDialog() async {
    final textController = TextEditingController();
    final result = await showDialog<String>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('Import rules list'),
        content: SizedBox(
          width: 480,
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                'Paste domain hostnames or CSV lines (one per line). Format: domain,scope,action,notes',
                style: Theme.of(ctx).textTheme.bodySmall,
              ),
              const SizedBox(height: AegisSpacing.md),
              TextField(
                controller: textController,
                maxLines: 8,
                decoration: const InputDecoration(
                  hintText:
                      'example.com\n*.social-hub.com,SUBDOMAINS,BLOCK,Social media limit\nallowed.site.org,EXACT,ALLOW,Allowed portal',
                ),
              ),
            ],
          ),
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(ctx),
            child: const Text('Cancel'),
          ),
          FilledButton(
            onPressed: () => Navigator.pop(ctx, textController.text),
            child: const Text('Import'),
          ),
        ],
      ),
    );

    if (result == null || result.trim().isEmpty || !mounted) return;
    final lines = result
        .split(RegExp(r'\r?\n'))
        .map((l) => l.trim())
        .where((l) => l.isNotEmpty);
    var added = 0;
    var failed = 0;
    for (final line in lines) {
      if (line.startsWith('#') || line.toLowerCase().startsWith('domain,')) {
        continue;
      }
      final parts = line.split(',');
      final domain = parts[0].trim().replaceFirst(RegExp(r'^\*\.'), '');
      final scope = parts.length > 1 && parts[1].trim().toUpperCase() == 'EXACT'
          ? 'EXACT'
          : 'SUBDOMAINS';
      final action =
          parts.length > 2 && parts[2].trim().toUpperCase() == 'ALLOW'
          ? 'ALLOW'
          : 'BLOCK';
      final notes = parts.length > 3
          ? parts.sublist(3).join(',').replaceAll('"', '').trim()
          : '';

      try {
        await widget.controller.validateDomain(domain, scope);
        await widget.controller.mutate('rules.add', {
          'domain': domain,
          'match_scope': scope,
          'action': action,
          'category': 'custom',
          'enabled': true,
          if (notes.isNotEmpty) 'notes': notes,
        });
        added++;
      } catch (_) {
        failed++;
      }
    }
    if (!mounted) return;
    notice(
      context,
      'Import complete: $added rules added${failed > 0 ? ', $failed skipped/invalid' : ''}.',
    );
  }

  void showSyntaxGuide() {
    showDialog(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('How rules match'),
        content: SizedBox(
          width: 460,
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                'A rule works on a whole website name, not on one page of it.',
                style: Theme.of(ctx).textTheme.bodyMedium,
              ),
              const SizedBox(height: AegisSpacing.md),
              const Text(
                'Only this name',
                style: TextStyle(fontWeight: FontWeight.w600),
              ),
              const SizedBox(height: AegisSpacing.xs),
              Text(
                '"example.com" matches example.com, but not mail.example.com.',
                style: Theme.of(ctx).textTheme.bodySmall,
              ),
              const SizedBox(height: AegisSpacing.md),
              const Text(
                'This name and everything under it',
                style: TextStyle(fontWeight: FontWeight.w600),
              ),
              const SizedBox(height: AegisSpacing.xs),
              Text(
                '"example.com" matches example.com, mail.example.com and api.test.example.com.',
                style: Theme.of(ctx).textTheme.bodySmall,
              ),
            ],
          ),
        ),
        actions: [
          FilledButton(
            onPressed: () => Navigator.pop(ctx),
            child: const Text('Close'),
          ),
        ],
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final c = widget.controller;
    final s = c.snapshot;
    final dark = Theme.of(context).brightness == Brightness.dark;
    final surface = dark ? AegisColors.surface1Dark : AegisColors.surface1Light;
    final surface2 = dark
        ? AegisColors.surface2Dark
        : AegisColors.surface2Light;
    final subtleBorder = dark
        ? AegisColors.subtleBorderDark
        : AegisColors.subtleBorderLight;

    final blockedCount = s.rules.where((r) => r.action == 'BLOCK').length;
    final allowedCount = s.rules.where((r) => r.action == 'ALLOW').length;
    final activeCount = s.rules.where((r) => r.enabled).length;

    final filteredRows = s.rules
        .where(
          (r) =>
              (filter == 'ALL' ||
                  (filter == 'BLOCK' && r.action == 'BLOCK') ||
                  (filter == 'ALLOW' && r.action == 'ALLOW') ||
                  (filter == 'ACTIVE' && r.enabled) ||
                  (filter == 'DISABLED' && !r.enabled)) &&
              (r.domain.toLowerCase().contains(query.toLowerCase()) ||
                  r.notes.toLowerCase().contains(query.toLowerCase())),
        )
        .toList();
    final pageCount = filteredRows.isEmpty
        ? 1
        : (filteredRows.length / pageSize).ceil();
    if (page >= pageCount) page = pageCount - 1;
    final pageStart = page * pageSize;
    final rows = filteredRows.skip(pageStart).take(pageSize).toList();

    selected.removeWhere((id) => !s.rules.any((r) => r.id == id));
    final visibleIds = rows
        .where((r) => r.source == 'user')
        .map((r) => r.id)
        .toSet();
    final selectedVisible = selected.intersection(visibleIds);
    final bool? all = selectedVisible.isEmpty
        ? false
        : selectedVisible.length == visibleIds.length
        ? true
        : null;

    return SingleChildScrollView(
      padding: const EdgeInsets.only(bottom: AegisSpacing.xl),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          // 2. Quick Add Bar & Creation Tools Card
          Container(
            padding: const EdgeInsets.all(20),
            decoration: BoxDecoration(
              color: surface,
              borderRadius: AegisRadii.hero,
            ),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(
                  children: [
                    Expanded(
                      child: TextField(
                        controller: quickDomain,
                        decoration: const InputDecoration(
                          hintText: 'example.com',
                          prefixIcon: Icon(AegisIcons.website, size: 18),
                        ),
                        onSubmitted: (_) => quickAdd(),
                      ),
                    ),
                    const SizedBox(width: AegisSpacing.sm),
                    Container(
                      height: 42,
                      padding: const EdgeInsets.symmetric(horizontal: 10),
                      decoration: BoxDecoration(
                        color: surface2,
                        borderRadius: AegisRadii.control,
                        border: Border.all(color: subtleBorder),
                      ),
                      child: DropdownButtonHideUnderline(
                        child: DropdownButton<String>(
                          value: quickAction,
                          items: const [
                            DropdownMenuItem(
                              value: 'BLOCK',
                              child: Text(
                                'Always block',
                                style: TextStyle(fontSize: 13),
                              ),
                            ),
                            DropdownMenuItem(
                              value: 'ALLOW',
                              child: Text(
                                'Always allow',
                                style: TextStyle(fontSize: 13),
                              ),
                            ),
                          ],
                          onChanged: (v) => setState(() => quickAction = v!),
                        ),
                      ),
                    ),
                    const SizedBox(width: AegisSpacing.sm),
                    FilledButton.icon(
                      style: FilledButton.styleFrom(
                        shape: const StadiumBorder(),
                        minimumSize: const Size(0, 42),
                        padding: const EdgeInsets.symmetric(horizontal: 16),
                      ),
                      onPressed:
                          s.connected &&
                              (!s.policyLocked || quickAction == 'BLOCK') &&
                              !c.mutating
                          ? quickAdd
                          : null,
                      icon: const Icon(AegisIcons.add, size: 16),
                      label: const Text('Add rule'),
                    ),
                  ],
                ),
                const SizedBox(height: AegisSpacing.sm),
                Row(
                  children: [
                    Text(
                      'Covers the website and everything under it.',
                      style: context.text.bodySmall,
                    ),
                    const SizedBox(width: 4),
                    TextButton(
                      onPressed: showSyntaxGuide,
                      child: const Text('How rules match'),
                    ),
                    const Spacer(),
                    TextButton.icon(
                      onPressed: () =>
                          setState(() => showSimulator = !showSimulator),
                      icon: Icon(
                        showSimulator ? AegisIcons.collapse : AegisIcons.test,
                        size: 15,
                      ),
                      label: Text(
                        showSimulator ? 'Hide rule check' : 'Test my rules',
                      ),
                    ),
                  ],
                ),

                // Expandable Rule Testing Simulator
                if (showSimulator) ...[
                  Divider(height: AegisSpacing.lg, color: subtleBorder),
                  Row(
                    children: [
                      Expanded(
                        child: Container(
                          height: 38,
                          decoration: BoxDecoration(
                            color: surface2,
                            borderRadius: AegisRadii.control,
                            border: Border.all(color: subtleBorder),
                          ),
                          child: TextField(
                            controller: testDomainController,
                            decoration: const InputDecoration(
                              hintText:
                                  'Enter test domain e.g. api.sub.example.com',
                              prefixIcon: Icon(AegisIcons.search, size: 16),
                              border: InputBorder.none,
                              contentPadding: EdgeInsets.symmetric(vertical: 8),
                            ),
                            onSubmitted: (_) => _runDomainTest(s.rules),
                          ),
                        ),
                      ),
                      const SizedBox(width: AegisSpacing.sm),
                      FilledButton.tonal(
                        onPressed: () => _runDomainTest(s.rules),
                        child: const Text('Check my rules'),
                      ),
                    ],
                  ),
                  if (testResult != null) ...[
                    const SizedBox(height: AegisSpacing.sm),
                    Container(
                      padding: const EdgeInsets.symmetric(
                        horizontal: 12,
                        vertical: 8,
                      ),
                      decoration: BoxDecoration(
                        color: surface2,
                        borderRadius: AegisRadii.control,
                        border: Border.all(
                          color: testResult!.startsWith('Blocked')
                              ? AegisColors.error.withValues(alpha: 0.4)
                              : testResult!.startsWith('Allowed')
                              ? (dark
                                        ? AegisColors.emerald
                                        : AegisColors.successTextLight)
                                    .withValues(alpha: 0.4)
                              : subtleBorder,
                        ),
                      ),
                      child: Row(
                        children: [
                          Icon(
                            testResult!.startsWith('Blocked')
                                ? AegisIcons.block
                                : testResult!.startsWith('Allowed')
                                ? AegisIcons.done
                                : AegisIcons.info,
                            size: 16,
                            color: testResult!.startsWith('Blocked')
                                ? AegisColors.error
                                : testResult!.startsWith('Allowed')
                                ? (dark
                                      ? AegisColors.emerald
                                      : AegisColors.successTextLight)
                                : (dark
                                      ? AegisColors.secondaryTextDark
                                      : AegisColors.secondaryTextLight),
                          ),
                          const SizedBox(width: 8),
                          Expanded(
                            child: Text(
                              testResult!,
                              style: TextStyle(
                                fontFamily: 'Inter',
                                fontSize: 12,
                                fontWeight: FontWeight.w500,
                                color: testResult!.startsWith('Blocked')
                                    ? AegisColors.error
                                    : testResult!.startsWith('Allowed')
                                    ? (dark
                                          ? AegisColors.emerald
                                          : AegisColors.successTextLight)
                                    : null,
                              ),
                            ),
                          ),
                        ],
                      ),
                    ),
                  ],
                ],
              ],
            ),
          ),
          const SizedBox(height: AegisSpacing.lg),

          // 3. Workspace Toolbar & Filters
          Row(
            children: [
              // Filter Tabs
              _FilterTabPill(
                label: 'All ${s.rules.length}',
                selected: filter == 'ALL',
                onTap: () => setState(() {
                  filter = 'ALL';
                  page = 0;
                }),
              ),
              const SizedBox(width: AegisSpacing.xs),
              _FilterTabPill(
                label: 'Blocked $blockedCount',
                selected: filter == 'BLOCK',
                onTap: () => setState(() {
                  filter = 'BLOCK';
                  page = 0;
                }),
              ),
              const SizedBox(width: AegisSpacing.xs),
              _FilterTabPill(
                label: 'Allowed $allowedCount',
                selected: filter == 'ALLOW',
                onTap: () => setState(() {
                  filter = 'ALLOW';
                  page = 0;
                }),
              ),
              const SizedBox(width: AegisSpacing.xs),
              _FilterTabPill(
                label: 'Switched on $activeCount',
                selected: filter == 'ACTIVE',
                onTap: () => setState(() {
                  filter = 'ACTIVE';
                  page = 0;
                }),
              ),
              const Spacer(),
              // Import / Export tools
              OutlinedButton.icon(
                style: OutlinedButton.styleFrom(
                  minimumSize: const Size(0, 34),
                  padding: const EdgeInsets.symmetric(horizontal: 10),
                ),
                onPressed: showImportDialog,
                icon: const Icon(AegisIcons.importFile, size: 14),
                label: const Text('Import CSV', style: TextStyle(fontSize: 12)),
              ),
              const SizedBox(width: AegisSpacing.xs),
              OutlinedButton.icon(
                style: OutlinedButton.styleFrom(
                  minimumSize: const Size(0, 34),
                  padding: const EdgeInsets.symmetric(horizontal: 10),
                ),
                onPressed: () => exportCsv(s.rules),
                icon: const Icon(AegisIcons.exportFile, size: 14),
                label: const Text('Export CSV', style: TextStyle(fontSize: 12)),
              ),
            ],
          ),
          const SizedBox(height: AegisSpacing.md),

          // 4. Bulk Action Bar (When rules are selected)
          if (selected.isNotEmpty) ...[
            Container(
              padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 10),
              decoration: BoxDecoration(
                color: dark
                    ? AegisColors.surface2Dark
                    : AegisColors.surface2Light,
                borderRadius: AegisRadii.nestedTile,
                border: Border.all(
                  color: dark
                      ? AegisColors.emerald
                      : AegisColors.successTextLight,
                  width: 1,
                ),
              ),
              child: Row(
                children: [
                  Icon(
                    AegisIcons.done,
                    size: 16,
                    color: dark
                        ? AegisColors.emerald
                        : AegisColors.successTextLight,
                  ),
                  const SizedBox(width: AegisSpacing.xs),
                  Text(
                    '${selected.length} rules selected',
                    style: TextStyle(
                      fontFamily: 'Inter',
                      fontSize: 13,
                      fontWeight: FontWeight.w600,
                      color: dark
                          ? AegisColors.emerald
                          : AegisColors.successTextLight,
                    ),
                  ),
                  const Spacer(),
                  FilledButton.icon(
                    style: FilledButton.styleFrom(
                      backgroundColor: dark
                          ? AegisColors.emerald
                          : AegisColors.successTextLight,
                      foregroundColor: Colors.white,
                      minimumSize: const Size(0, 32),
                      padding: const EdgeInsets.symmetric(horizontal: 12),
                    ),
                    onPressed: c.mutating || s.policyLocked
                        ? null
                        : () => setStatusForSelected(
                            s.rules
                                .where((r) => selected.contains(r.id))
                                .toList(),
                            true,
                          ),
                    icon: const Icon(AegisIcons.enable, size: 14),
                    label: const Text('Enable', style: TextStyle(fontSize: 12)),
                  ),
                  const SizedBox(width: AegisSpacing.xs),
                  OutlinedButton.icon(
                    style: OutlinedButton.styleFrom(
                      minimumSize: const Size(0, 32),
                      padding: const EdgeInsets.symmetric(horizontal: 12),
                    ),
                    onPressed: c.mutating || s.policyLocked
                        ? null
                        : () => setStatusForSelected(
                            s.rules
                                .where((r) => selected.contains(r.id))
                                .toList(),
                            false,
                          ),
                    icon: const Icon(AegisIcons.pause, size: 14),
                    label: const Text(
                      'Disable',
                      style: TextStyle(fontSize: 12),
                    ),
                  ),
                  const SizedBox(width: AegisSpacing.xs),
                  OutlinedButton.icon(
                    style: OutlinedButton.styleFrom(
                      foregroundColor: AegisColors.error,
                      side: const BorderSide(
                        color: AegisColors.error,
                        width: 0.8,
                      ),
                      minimumSize: const Size(0, 32),
                      padding: const EdgeInsets.symmetric(horizontal: 12),
                    ),
                    onPressed: c.mutating || s.policyLocked
                        ? null
                        : () => remove(
                            s.rules
                                .where((r) => selected.contains(r.id))
                                .toList(),
                          ),
                    icon: const Icon(AegisIcons.delete, size: 14),
                    label: const Text('Delete', style: TextStyle(fontSize: 12)),
                  ),
                  const SizedBox(width: AegisSpacing.xs),
                  TextButton(
                    style: TextButton.styleFrom(
                      minimumSize: const Size(0, 32),
                      padding: const EdgeInsets.symmetric(horizontal: 8),
                    ),
                    onPressed: () => setState(() => selected.clear()),
                    child: const Text(
                      'Clear selection',
                      style: TextStyle(fontSize: 12),
                    ),
                  ),
                ],
              ),
            ),
            const SizedBox(height: AegisSpacing.md),
          ],

          // 5. Full-Width Rules Table Card
          Container(
            decoration: BoxDecoration(
              color: surface,
              borderRadius: AegisRadii.hero,
            ),
            clipBehavior: Clip.antiAlias,
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                if (!s.connected)
                  const EmptyState(
                    'Connect to manage rules',
                    'The background service is disconnected. Existing rules have not been changed.',
                    icon: AegisIcons.disconnected,
                  )
                else if (!s.rulesReadable)
                  const EmptyState(
                    'Your rules are hidden here',
                    'Only an administrator can read them. You can still add a rule above; Windows will ask for approval.',
                    icon: AegisIcons.lock,
                  )
                else if (filteredRows.isEmpty && query.isNotEmpty)
                  EmptyState(
                    'No matching rules',
                    'No rules found matching "$query". Clear search to show all configured rules.',
                    icon: AegisIcons.search,
                    action: TextButton(
                      onPressed: () => setState(() {
                        query = '';
                        page = 0;
                      }),
                      child: const Text('Clear search'),
                    ),
                  )
                else if (rows.isEmpty)
                  const EmptyState(
                    'No rules yet',
                    'Add a website above to always block or always allow it.',
                    icon: AegisIcons.rules,
                  )
                else ...[
                  LayoutBuilder(
                    builder: (context, table) => SingleChildScrollView(
                      scrollDirection: Axis.horizontal,
                      child: ConstrainedBox(
                        constraints: BoxConstraints(
                          minWidth: math.max(800, table.maxWidth),
                        ),
                        child: DataTable(
                          showCheckboxColumn: false,
                          columnSpacing: 24,
                          horizontalMargin: 18,
                          columns: [
                            DataColumn(
                              label: Checkbox(
                                tristate: true,
                                value: all,
                                onChanged: s.policyLocked
                                    ? null
                                    : (v) => setState(() {
                                        if (v == true) {
                                          selected.addAll(visibleIds);
                                        } else {
                                          selected.removeAll(visibleIds);
                                        }
                                      }),
                              ),
                            ),
                            const DataColumn(label: Text('Website')),
                            const DataColumn(label: Text('Covers')),
                            const DataColumn(label: Text('Rule')),
                            const DataColumn(label: Text('Notes')),
                            const DataColumn(label: Text('Added')),
                            const DataColumn(label: Text('On')),
                            const DataColumn(label: Text('')),
                          ],
                          rows: [
                            for (final r in rows)
                              DataRow(
                                selected: selected.contains(r.id),
                                onSelectChanged:
                                    r.source == 'user' && !s.policyLocked
                                    ? (val) => setState(() {
                                        if (val == true) {
                                          selected.add(r.id);
                                        } else {
                                          selected.remove(r.id);
                                        }
                                      })
                                    : null,
                                cells: [
                                  DataCell(
                                    Checkbox(
                                      value: selected.contains(r.id),
                                      onChanged:
                                          r.source == 'user' && !s.policyLocked
                                          ? (val) => setState(() {
                                              if (val == true) {
                                                selected.add(r.id);
                                              } else {
                                                selected.remove(r.id);
                                              }
                                            })
                                          : null,
                                    ),
                                  ),
                                  DataCell(
                                    Row(
                                      children: [
                                        Icon(
                                          AegisIcons.website,
                                          size: 15,
                                          color: dark
                                              ? AegisColors.secondaryTextDark
                                              : AegisColors.secondaryTextLight,
                                        ),
                                        const SizedBox(width: 8),
                                        SelectableText(
                                          r.domain,
                                          style: const TextStyle(
                                            fontFamily: 'Inter',
                                            fontWeight: FontWeight.w600,
                                            fontSize: 13,
                                          ),
                                        ),
                                      ],
                                    ),
                                  ),
                                  DataCell(
                                    Container(
                                      padding: const EdgeInsets.symmetric(
                                        horizontal: 8,
                                        vertical: 3,
                                      ),
                                      decoration: BoxDecoration(
                                        color: surface2,
                                        borderRadius: AegisRadii.control,
                                      ),
                                      child: Text(
                                        r.scope == 'SUBDOMAINS'
                                            ? 'Everything under it'
                                            : 'Only this name',
                                        style: TextStyle(
                                          fontSize: 11,
                                          fontWeight: FontWeight.w500,
                                          color: dark
                                              ? AegisColors.secondaryTextDark
                                              : AegisColors.secondaryTextLight,
                                        ),
                                      ),
                                    ),
                                  ),
                                  DataCell(
                                    Container(
                                      padding: const EdgeInsets.symmetric(
                                        horizontal: 8,
                                        vertical: 3,
                                      ),
                                      decoration: BoxDecoration(
                                        color: r.action == 'BLOCK'
                                            ? (dark
                                                  ? AegisColors
                                                        .errorContainerDark
                                                  : AegisColors
                                                        .errorContainerLight)
                                            : (dark
                                                  ? AegisColors
                                                        .successContainerDark
                                                  : AegisColors
                                                        .successContainerLight),
                                        borderRadius: AegisRadii.control,
                                      ),
                                      child: Text(
                                        r.action == 'BLOCK' ? 'Block' : 'Allow',
                                        style: TextStyle(
                                          fontSize: 11,
                                          fontWeight: FontWeight.w700,
                                          color: r.action == 'BLOCK'
                                              ? (dark
                                                    ? AegisColors.errorDark
                                                    : AegisColors.errorLight)
                                              : (dark
                                                    ? AegisColors.successDark
                                                    : AegisColors
                                                          .successTextLight),
                                        ),
                                      ),
                                    ),
                                  ),
                                  DataCell(
                                    Text(
                                      r.notes.isNotEmpty ? r.notes : '—',
                                      style: Theme.of(context)
                                          .textTheme
                                          .bodySmall
                                          ?.copyWith(fontSize: 12),
                                    ),
                                  ),
                                  DataCell(
                                    Text(
                                      r.createdAt.isNotEmpty
                                          ? r.createdAt.split('T').first
                                          : 'Recent',
                                      style: Theme.of(context)
                                          .textTheme
                                          .bodySmall
                                          ?.copyWith(fontSize: 12),
                                    ),
                                  ),
                                  DataCell(
                                    AegisSwitch(
                                      value: r.enabled,
                                      onChanged:
                                          c.mutating ||
                                              r.source != 'user' ||
                                              s.policyLocked
                                          ? null
                                          : (val) async {
                                              try {
                                                await c.mutate(
                                                  'rules.update',
                                                  r.replacement(val),
                                                );
                                                if (!context.mounted) return;
                                                ScaffoldMessenger.of(context)
                                                  ..hideCurrentSnackBar()
                                                  ..showSnackBar(
                                                    SnackBar(
                                                      duration: const Duration(
                                                        seconds: 4,
                                                      ),
                                                      content: Text(
                                                        val
                                                            ? 'Rule enabled.'
                                                            : 'Rule disabled.',
                                                      ),
                                                      action: SnackBarAction(
                                                        label: 'Undo',
                                                        onPressed: () =>
                                                            backendAction(
                                                              context,
                                                              c,
                                                              'rules.update',
                                                              r.replacement(
                                                                r.enabled,
                                                              ),
                                                              success:
                                                                  'Previous rule state restored.',
                                                            ),
                                                      ),
                                                    ),
                                                  );
                                              } on BackendException catch (e) {
                                                if (context.mounted) {
                                                  notice(context, e.message);
                                                }
                                              }
                                            },
                                    ),
                                  ),
                                  DataCell(
                                    PopupMenuButton<String>(
                                      enabled:
                                          r.source == 'user' &&
                                          !s.policyLocked &&
                                          !c.mutating,
                                      icon: const Icon(
                                        AegisIcons.more,
                                        size: 18,
                                      ),
                                      onSelected: (action) {
                                        if (action == 'edit') {
                                          edit(r);
                                        } else if (action == 'copy') {
                                          Clipboard.setData(
                                            ClipboardData(text: r.domain),
                                          );
                                          notice(context, 'Domain copied.');
                                        } else {
                                          remove([r]);
                                        }
                                      },
                                      itemBuilder: (_) => const [
                                        PopupMenuItem(
                                          value: 'edit',
                                          child: Text('Edit rule'),
                                        ),
                                        PopupMenuItem(
                                          value: 'copy',
                                          child: Text('Copy domain'),
                                        ),
                                        PopupMenuItem(
                                          value: 'delete',
                                          child: Text('Delete rule'),
                                        ),
                                      ],
                                    ),
                                  ),
                                ],
                              ),
                          ],
                        ),
                      ),
                    ),
                  ),
                  // Footer: Showing count, search bar, pagination
                  Padding(
                    padding: const EdgeInsets.symmetric(
                      horizontal: 18,
                      vertical: 12,
                    ),
                    child: Row(
                      children: [
                        Text(
                          filteredRows.isEmpty
                              ? '0 rules'
                              : '${pageStart + 1}–${pageStart + rows.length} of ${filteredRows.length} custom rules',
                          style: Theme.of(
                            context,
                          ).textTheme.bodySmall?.copyWith(fontSize: 12),
                        ),
                        const Spacer(),
                        SizedBox(
                          width: 220,
                          height: 34,
                          child: TextField(
                            decoration: InputDecoration(
                              hintText: 'Search rules…',
                              prefixIcon: const Icon(
                                AegisIcons.search,
                                size: 15,
                              ),
                              contentPadding: const EdgeInsets.symmetric(
                                vertical: 6,
                              ),
                              isDense: true,
                              border: OutlineInputBorder(
                                borderRadius: AegisRadii.control,
                                borderSide: BorderSide(color: subtleBorder),
                              ),
                            ),
                            onChanged: (v) => setState(() {
                              query = v;
                              page = 0;
                            }),
                          ),
                        ),
                        const SizedBox(width: AegisSpacing.sm),
                        if (pageCount > 1) ...[
                          TextButton(
                            onPressed: page > 0
                                ? () => setState(() => page--)
                                : null,
                            child: const Text(
                              'Previous',
                              style: TextStyle(fontSize: 12),
                            ),
                          ),
                          TextButton(
                            onPressed: page + 1 < pageCount
                                ? () => setState(() => page++)
                                : null,
                            child: const Text(
                              'Next',
                              style: TextStyle(fontSize: 12),
                            ),
                          ),
                        ],
                      ],
                    ),
                  ),
                ],
              ],
            ),
          ),
        ],
      ),
    );
  }
}

class _FilterTabPill extends StatelessWidget {
  const _FilterTabPill({
    required this.label,
    required this.selected,
    required this.onTap,
  });

  final String label;
  final bool selected;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final dark = Theme.of(context).brightness == Brightness.dark;
    final primary = dark
        ? AegisColors.sunriseAccentDark
        : AegisColors.sunriseAccentLight;
    final surface = dark ? AegisColors.surface1Dark : AegisColors.surface1Light;
    final subtleBorder = dark
        ? AegisColors.subtleBorderDark
        : AegisColors.subtleBorderLight;

    return InkWell(
      onTap: onTap,
      borderRadius: AegisRadii.pill,
      child: AnimatedContainer(
        duration: const Duration(milliseconds: 120),
        padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 7),
        decoration: BoxDecoration(
          color: selected ? primary.withValues(alpha: 0.12) : surface,
          borderRadius: AegisRadii.pill,
          border: Border.all(
            color: selected ? primary : subtleBorder,
            width: selected ? 1.2 : 0.8,
          ),
        ),
        child: Text(
          label,
          style: TextStyle(
            fontFamily: 'Inter',
            fontSize: 12,
            fontWeight: selected ? FontWeight.w600 : FontWeight.w500,
            color: selected ? primary : null,
          ),
        ),
      ),
    );
  }
}

/// Redesigned Add / Edit Rule Dialog with Domain input first, then Action, Scope, and Notes
class _RuleDialog extends StatefulWidget {
  const _RuleDialog({
    required this.controller,
    this.rule,
    this.initialDomain,
    this.initialScope,
  });
  final BackendController controller;
  final RuleRecord? rule;
  final String? initialDomain, initialScope;

  @override
  State<_RuleDialog> createState() => _RuleDialogState();
}

class _RuleDialogState extends State<_RuleDialog> {
  late final TextEditingController domain = TextEditingController(
    text: widget.rule?.domain ?? widget.initialDomain ?? '',
  );
  late final TextEditingController notes = TextEditingController(
    text: widget.rule?.notes ?? '',
  );
  late final FocusNode notesFocus = FocusNode();
  late String scope = widget.rule?.scope ?? widget.initialScope ?? 'SUBDOMAINS',
      action = widget.rule?.action ?? 'BLOCK';
  String? error;
  bool checking = false;

  bool get plausible {
    final value = domain.text.trim();
    return value.isNotEmpty &&
        !value.contains(RegExp(r'[\s/\\:*?#@]')) &&
        value.contains('.') &&
        value.length <= 253;
  }

  @override
  void dispose() {
    domain.dispose();
    notes.dispose();
    notesFocus.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => AlertDialog(
    title: Text(widget.rule == null ? 'Add custom rule' : 'Edit custom rule'),
    content: SizedBox(
      width: 440,
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            'Enter just the name, without https:// or a page address.',
            style: Theme.of(context).textTheme.bodySmall,
          ),
          const SizedBox(height: AegisSpacing.md),
          // 1. Domain first
          TextField(
            controller: domain,
            autofocus: true,
            onChanged: (_) => setState(
              () => error = domain.text.isNotEmpty && !plausible
                  ? 'Enter a domain without URLs, paths or spaces.'
                  : null,
            ),
            decoration: InputDecoration(
              labelText: 'Website',
              hintText: 'example.com',
              errorText: error,
            ),
          ),
          const SizedBox(height: AegisSpacing.sm),
          // 2. Policy Action
          DropdownButtonFormField<String>(
            initialValue: action,
            decoration: const InputDecoration(labelText: 'Rule'),
            items: const [
              DropdownMenuItem(value: 'BLOCK', child: Text('Always block')),
              DropdownMenuItem(value: 'ALLOW', child: Text('Always allow')),
            ],
            onChanged: (v) => setState(() => action = v!),
          ),
          const SizedBox(height: AegisSpacing.sm),
          // 3. Match Scope
          DropdownButtonFormField<String>(
            key: ValueKey(scope),
            initialValue: scope,
            decoration: const InputDecoration(labelText: 'Covers'),
            items: const [
              DropdownMenuItem(value: 'EXACT', child: Text('Only this name')),
              DropdownMenuItem(
                value: 'SUBDOMAINS',
                child: Text('This name and everything under it'),
              ),
            ],
            onChanged: (v) => setState(() => scope = v!),
          ),
          const SizedBox(height: AegisSpacing.sm),
          // 4. Notes
          InputDecorator(
            decoration: const InputDecoration(
              labelText: 'Notes (optional)',
              hintText: 'Reason or context for this rule',
            ),
            child: EditableText(
              controller: notes,
              focusNode: notesFocus,
              style: Theme.of(context).textTheme.bodyMedium!,
              cursorColor: Theme.of(context).colorScheme.primary,
              backgroundCursorColor: Colors.transparent,
            ),
          ),
        ],
      ),
    ),
    actions: [
      TextButton(
        onPressed: checking ? null : () => Navigator.pop(context),
        child: const Text('Cancel'),
      ),
      FilledButton(
        onPressed: !plausible || checking
            ? null
            : () async {
                setState(() => checking = true);
                try {
                  await widget.controller.validateDomain(
                    domain.text.trim(),
                    scope,
                  );
                  if (!context.mounted) return;
                  Navigator.pop(context, <String, dynamic>{
                    'domain': domain.text.trim(),
                    'match_scope': scope,
                    'action': action,
                    'category': widget.rule?.category ?? 'custom',
                    'enabled': widget.rule?.enabled ?? true,
                    if (notes.text.trim().isNotEmpty)
                      'notes': notes.text.trim(),
                    if (widget.rule != null) 'id': widget.rule!.id,
                  });
                } on BackendException catch (e) {
                  if (mounted) setState(() => error = e.message);
                } finally {
                  if (mounted) setState(() => checking = false);
                }
              },
        child: Text(checking ? 'Validating…' : 'Save rule'),
      ),
    ],
  );
}
