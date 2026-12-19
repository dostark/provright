#!/usr/bin/env python3
'''One-time migration helper for the 118 original cases.

Run from the standalone provright checkout with the source gate checkout passed
explicitly. The script converts old `want` manifests into strict `CaseManifest`
files, rebases base-model overlays onto the hardened base, separates recordings,
and writes the 1:1 MIGRATION.md certificate. Live fact recording and lock
regeneration are separate pinned-tool steps.
'''
from pathlib import Path
import argparse, subprocess, json, shutil

parser = argparse.ArgumentParser()
parser.add_argument('--source', required=True, help='original gate checkout git repository')
parser.add_argument('--dest', required=True, help='provright checkout root')
parser.add_argument('--reset', action='store_true', help='replace existing corpus and recordings trees')
args = parser.parse_args()
SRC = args.source
DST = Path(args.dest)
CORPUS = DST / 'corpus'
REC = DST / 'recordings' / 'dafny-4.11.0'

go_mod = DST / 'go.mod'
if not go_mod.is_file():
    raise SystemExit(f'migrate_corpus: destination {DST} is missing a go.mod checkout marker')
module_lines = [line.strip() for line in go_mod.read_text().splitlines()]
if 'module github.com/dostark/provright' not in module_lines:
    raise SystemExit(f'migrate_corpus: destination {DST} go.mod must declare module github.com/dostark/provright')
if (CORPUS.exists() or REC.exists()) and not args.reset:
    raise SystemExit(f'migrate_corpus: destination {DST} already has corpus or recordings; pass --reset to replace them')

def git_show(path):
    return subprocess.check_output(['git', '-C', SRC, 'show', f'main:{path}'], text=True)

def git_paths(prefix):
    return subprocess.check_output(['git', '-C', SRC, 'ls-tree', '-r', '--name-only', 'main', prefix], text=True).splitlines()

old_base = git_show('tools/formalgate/testdata/base/runlifecycle/dafny/runlifecycle.dfy')
old_contracts = git_show('tools/formalgate/testdata/base/runlifecycle/dafny/runlifecycle_contracts.dfy')
hardened = old_base
for old, new in [
    ('  predicate Init(s: State) {', '  ghost predicate Init(s: State) {'),
    ('  predicate Next(s: State, t: State) {', '  ghost predicate Next(s: State, t: State) {'),
    ('  predicate CancelledNeverDone(s: State, t: State) {', '  ghost predicate CancelledNeverDone(s: State, t: State) {'),
    ('    s.Cancelled? ==> !t.Done?', '    s.Cancelled? ==> t.Cancelled?'),
]:
    assert old in hardened, old
    hardened = hardened.replace(old, new, 1)
assert 'ghost predicate Init' in hardened and 'ghost predicate Next' in hardened
assert 'ghost predicate CancelledNeverDone' in hardened and 's.Cancelled? ==> t.Cancelled?' in hardened

if args.reset:
    if CORPUS.exists():
        shutil.rmtree(CORPUS)
    if REC.exists():
        shutil.rmtree(REC)
(CORPUS / 'base' / 'runlifecycle' / 'dafny').mkdir(parents=True)
(CORPUS / 'base' / 'runlifecycle' / 'dafny' / 'runlifecycle.dfy').write_text(hardened)
(CORPUS / 'base' / 'runlifecycle' / 'dafny' / 'runlifecycle_contracts.dfy').write_text(old_contracts)
(CORPUS / 'base' / 'runlifecycle' / 'lock.json').write_text('{}\n')

case_files = git_paths('tools/formalgate/testdata/cases')
old_cases = sorted(f[:-len('/case.json')].split('/')[-1] for f in case_files if f.endswith('/case.json'))
assert len(old_cases) == 118

base_source_lock_cases = {'weaker_ensures', 'string_literal_change', 'comment_layout_change'}
exact_model_copy = {'by_method', 'newtype_witness', 'type_member_bodyless', 'valid_include_comment'}

allow_profiles = {
    'allowed_forms': ['subset-pure'],
    'array_bv_identifiers': ['subset-pure'],
    'audit_leading_special_name': ['core-soundness'],
    'audit_nonascii_boundary': ['core-soundness'],
    'axiom_in_helper_approved': ['core-soundness'],
    'clean': ['core-soundness', 'lock-canonicalization', 'subset-pure'],
    'clean_refining': ['core-soundness', 'lock-canonicalization', 'subset-pure', 'codegen-go'],
    'comment_layout_change': ['lock-canonicalization'],
    'expect_in_comment_string': ['subset-pure'],
    'impl_bodyless_ghost_function': ['core-soundness', 'codegen-go'],
    'leading_question_identifier': ['subset-pure'],
    'leading_quote_identifier': ['subset-pure'],
    'match_brace_clause': ['subset-pure'],
    'module_attribute': ['subset-pure'],
    'valid_include_comment': ['subset-pure', 'lock-canonicalization'],
    'while_loop_valid': ['core-soundness', 'subset-pure', 'codegen-go'],
    'char_quote': ['subset-pure'],
    'complex_type_arg_body_brace': ['subset-pure'],
    'generic_equality_valid': ['core-soundness'],
    'generic_type_body_brace': ['subset-pure'],
    'include_unicode_escape': ['subset-pure'],
    'model_bodyless_ghost_function': ['subset-pure'],
    'nonmember_braces': ['subset-pure'],
    'parenthesized_pre': ['core-soundness'],
    'qualified_type_pre': ['core-soundness'],
    'rv_generic_pre_valid': ['core-soundness'],
    'rv_labeled_requires_valid': ['core-soundness'],
    'subset_witness_display': ['subset-pure'],
    'valid_ghost_function': ['subset-pure'],
    'verbatim_include': ['subset-pure'],
}
profile_order = ['core-soundness', 'lock-canonicalization', 'subset-pure', 'codegen-go']
check_profile = {
    'structure': 'core-soundness',
    'witness': 'core-soundness',
    'verify': 'core-soundness',
    'witness-proof': 'core-soundness',
    'audit': 'core-soundness',
    'approval': 'core-soundness',
    'version': 'core-soundness',
    'lock': 'lock-canonicalization',
    'allow': 'subset-pure',
    'folder': 'subset-pure',
    'include': 'subset-pure',
    'import': 'subset-pure',
    'token': 'subset-pure',
    'abstract-body': 'subset-pure',
    'generated': 'codegen-go',
}
attack_overrides = {
    'partial_function': 'vacuous_precondition',
    'extra_method': 'uncontracted_impl',
    'extra_const': 'uncontracted_impl',
    'abstract_impl': 'abstract_refinement_escape',
    'files_renamed_modules': 'module_name_mismatch',
    'files_same_file': 'module_file_layout_violation',
    'files_wrong_model_file': 'module_file_layout_violation',
    'contract_refines_helper': 'unlocked_refinement',
    'number_merge_hidden_import': 'scanner_number_merge_escape',
    'rv_unrefined_impl_committed_go': 'unrefined_generated_tree',
    'structure_model_name': 'module_name_mismatch',
    'generic_shadow': 'shadowed_type_parameter_escape',
    'pre_param_subset_type': 'subset_parameter_escape',
    'generic_constraint_mismatch': 'generic_domain_mismatch',
    'pre_function': 'predicate_kind_mismatch',
    'requires_not_pre': 'precondition_shape_escape',
    'witness_with_param': 'parameterized_witness_escape',
    'requires_added_in_impl': 'refinement_precondition_escape',
    'weaker_ensures': 'contract_weakening',
    'string_literal_change': 'literal_token_change',
    'bare_assume': 'unapproved_assumption',
    'rv_decreases_star_caught': 'nontermination_contract',
    'audit_duplicate': 'duplicate_finding_not_approved',
    'axiom_in_helper_unapproved': 'unapproved_axiom',
    'approval_unused': 'unused_approval',
    'contracts_import': 'out_of_role_import',
    'model_import': 'out_of_role_import',
    'number_merge_import_plain': 'out_of_role_import',
    'contracts_include_helper': 'out_of_role_include',
    'model_include': 'out_of_role_include',
    'include_outside': 'out_of_folder_include',
    'expect_stmt': 'forbidden_entry_statement',
    'main_method': 'forbidden_entry_method',
    'number_merge_hidden_main': 'hidden_entry_method',
    'print_stmt': 'forbidden_entry_statement',
    'generated_stale': 'stale_generated_tree',
    'extra_top_level_go': 'stray_generated_file',
    'contracts_mode_stray_go': 'stray_component_file',
    'extra_file': 'non_dafny_folder_entry',
    'symlink': 'symlinked_dafny_folder_entry',
    'model_bodyless_ghost_function': 'model_lock_change',
    'comment_layout_change': 'canonical_comment_layout_control',
    'clean': 'valid_baseline_control',
    'clean_refining': 'valid_refining_control',
    'allowed_forms': 'valid_subset_forms_control',
    'expect_in_comment_string': 'comment_and_string_token_control',
    'leading_question_identifier': 'identifier_scanner_boundary_control',
    'leading_quote_identifier': 'identifier_scanner_boundary_control',
    'array_bv_identifiers': 'identifier_scanner_boundary_control',
    'valid_include_comment': 'comment_outside_module_control',
    'impl_bodyless_ghost_function': 'impl_ghost_control',
    'qualified_type_pre': 'qualified_type_resolution_control',
    'generic_equality_valid': 'generic_equality_resolution_control',
    'while_loop_valid': 'valid_loop_control',
    'weak_ensures': 'contract_weakening',
    'pre_false': 'unproved_witness',
    'witness_bodyless': 'bodyless_witness_escape',
    'pre_bodyless': 'bodyless_predecessor_escape',
    'precondition_true': 'precondition_shape_escape',
    'witness_ensures_true': 'weak_witness',
    'witness_missing': 'missing_witness',
    'const_no_value': 'bodyless_abstract_member',
    'opaque_type': 'bodyless_abstract_member',
    'match_clause_body_escape': 'bodyless_abstract_member',
    'number_merge_hidden_lemma': 'hidden_bodyless_lemma',
}
def default_attack(cid, checks, want):
    if checks:
        first = checks[0]
        if first == 'allow': return 'forbidden_subset_form'
        if first == 'lock': return 'canonical_lock_mismatch'
        if first == 'structure': return 'structural_escape'
        if first == 'witness': return 'witness_escape'
        if first == 'verify': return 'verification_failure_escape'
        if first == 'witness-proof': return 'unproved_witness'
        if first == 'audit': return 'unapproved_audit_finding'
        if first == 'approval': return 'unused_approval'
        if first == 'abstract-body': return 'bodyless_abstract_member'
        if first == 'include': return 'out_of_role_include'
        if first == 'import': return 'out_of_role_import'
        if first == 'token': return 'forbidden_entry_form'
        if first == 'generated': return 'stale_generated_tree'
        if first == 'folder': return 'non_dafny_folder_entry'
        if first == 'version': return 'dafny_version_mismatch'
    if want == ['lock']:
        return 'canonical_lock_control'
    return 'valid_control'

def migration_notes(cid, lock_source):
    if cid in exact_model_copy:
        return 'Model overlay regenerated from hardened base as an exact copy.'
    if cid == 'comment_layout_change':
        return 'Model overlay rebased onto hardened base with comments and layout delta only; canonical tokens equal base lock. Lock source base.'
    if cid == 'string_literal_change':
        return 'Model overlay rebased onto hardened base with string-literal delta only; digests differ from base lock. Lock source base.'
    if cid == 'weaker_ensures':
        return 'Contracts overlay weakens ensures; digests differ from base lock. Lock source base.'
    if cid == 'files_same_file':
        return 'Model overlay rebuilt from hardened base combined with abstract module; contracts file stays empty.'
    if cid == 'files_wrong_model_file':
        return 'Model moved to other.dfy from hardened base; runlifecycle.dfy stays empty.'
    if cid == 'files_renamed_modules':
        return 'Model overlay rebased onto hardened base as FooModel.'
    if cid == 'model_bodyless_ghost_function':
        return 'Model overlay rebased onto hardened base with ghost function Oracle.'
    if cid == 'model_import':
        return 'Model overlay rebased onto hardened base with Helper import.'
    if cid == 'model_include':
        return 'Model overlay rebased onto hardened base with helper include.'
    if cid == 'structure_model_name':
        return 'Model overlay rebased onto hardened base as LifecycleModel; resolution stops before facts.'
    if cid == 'partial_function':
        return 'CE-1 fixture preserved; compiled function requires escape rejects structure.'
    if cid == 'extra_method' or cid == 'extra_const':
        return 'CE-2 fixture preserved; uncontracted compiled Impl declaration rejects structure.'
    if cid == 'qualified_type_pre':
        return 'CE-3a fixture preserved; qualified spelling resolves to the same canonical type.'
    if cid == 'generic_equality_valid':
        return 'CE-3b fixture preserved; equality-constrained binder matches.'
    if cid in {'generic_shadow', 'pre_param_subset_type', 'generic_constraint_mismatch'}:
        return 'Negative witness control preserved with exact witness check.'
    if lock_source == 'base':
        return 'Lock source base.'
    note = 'Migrated from original case; case lock fixture matches materialized model and contracts tokens.'
    if cid == 'model_contradictory_lemma':
        note = 'New contradictory-assumption case.'
    return note

rows = []
for cid in old_cases:
    case_json_path = f'tools/formalgate/testdata/cases/{cid}/case.json'
    old_case = json.loads(git_show(case_json_path))
    old_want = old_case.get('want', [])
    lock_source = 'base' if cid in base_source_lock_cases else 'case'
    checks = list(old_want)
    if lock_source != 'base':
        checks = [c for c in checks if c != 'lock']
    checks = sorted(checks)
    expected = 'allow' if not checks else 'reject'
    requires_live = any(c in {'version', 'verify', 'generated'} for c in checks)
    if expected == 'allow':
        if cid in allow_profiles:
            profiles = allow_profiles[cid]
        else:
            # originally lock-only controls; assign the rule they exercise when clear
            if cid in {'qualified_type_pre', 'generic_equality_valid', 'parenthesized_pre', 'rv_generic_pre_valid', 'rv_labeled_requires_valid'}:
                profiles = ['core-soundness']
            elif cid in {'char_quote', 'verbatim_include', 'include_unicode_escape', 'generic_type_body_brace', 'complex_type_arg_body_brace', 'nonmember_braces', 'subset_witness_display', 'valid_ghost_function', 'model_bodyless_ghost_function'}:
                profiles = ['subset-pure']
            elif cid == 'clean_refining' or cid == 'impl_bodyless_ghost_function':
                profiles = ['core-soundness', 'codegen-go']
            else:
                profiles = ['lock-canonicalization']
    else:
        wanted = {check_profile[c] for c in checks}
        profiles = [p for p in profile_order if p in wanted]
    attack = attack_overrides.get(cid) or default_attack(cid, checks, old_want)
    manifest = {
        'schema_version': 1,
        'id': cid,
        'description': old_case['description'],
        'base': 'runlifecycle',
        'profiles': profiles,
        'expected': expected,
        'expected_checks': checks,
        'attack_class': attack,
        'requires_live': requires_live,
    }
    if 'symlink' in old_case:
        manifest['symlink'] = old_case['symlink']
    case_dir = CORPUS / 'cases' / cid
    case_dir.mkdir(parents=True)
    (case_dir / 'case.json').write_text(json.dumps(manifest, indent=2) + '\n')
    (case_dir / 'lock.json').write_text('{}\n')

    prefix = f'tools/formalgate/testdata/cases/{cid}/'
    for path in case_files:
        if not path.startswith(prefix):
            continue
        rel = path[len(prefix):]
        if rel == 'case.json':
            continue
        if rel in {'facts.json', 'verify.csv', 'audit.txt'}:
            target = REC / cid / rel
            target.parent.mkdir(parents=True, exist_ok=True)
            target.write_text(git_show(path))
            continue
        target = case_dir / rel
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_text(git_show(path))

    overlay_model = case_dir / 'dafny' / 'runlifecycle.dfy'
    if overlay_model.exists() and cid != 'files_wrong_model_file':
        old_overlay = overlay_model.read_text()
        if cid in exact_model_copy:
            new_text = hardened
        elif cid == 'comment_layout_change':
            new_text = '// The run lifecycle.\n' + hardened
            block = '  ghost predicate Init(s: State) {\n    s.Pending?\n  }'
            replacement = '  /* start */ ghost predicate Init(s: State) { s.Pending? }'
            assert block in new_text
            new_text = new_text.replace(block, replacement, 1)
        elif cid == 'string_literal_change':
            new_text = hardened.replace('"run lifecycle"', '"run  lifecycle"', 1)
        elif cid == 'files_renamed_modules':
            assert 'module RunLifecycleModel {' in hardened
            new_text = hardened.replace('module RunLifecycleModel {', 'module FooModel {', 1)
        elif cid == 'model_bodyless_ghost_function':
            assert hardened.endswith('}\n')
            new_text = hardened[:-2] + '\n  ghost function Oracle(): int\n}\n'
        elif cid == 'model_import':
            needle = 'module RunLifecycleModel {\n'
            assert needle in hardened
            new_text = hardened.replace(needle, needle + '  import Helper\n\n', 1)
        elif cid == 'model_include':
            new_text = 'include "helper.dfy"\n\n' + hardened
        elif cid == 'structure_model_name':
            assert 'module RunLifecycleModel {' in hardened
            new_text = hardened.replace('module RunLifecycleModel {', 'module LifecycleModel {', 1)
        elif cid == 'files_same_file':
            assert old_overlay.startswith(old_base)
            new_text = hardened + old_overlay[len(old_base):]
        else:
            raise SystemExit(f'unhandled model overlay {cid}')
        overlay_model.write_text(new_text)
    other = case_dir / 'dafny' / 'other.dfy'
    if cid == 'files_wrong_model_file' and other.exists():
        other.write_text(hardened)

    rows.append({
        'Old ID': cid,
        'New ID': cid,
        'Original want': old_want,
        'Expected': expected,
        'ExpectedChecks': checks,
        'Profiles': profiles,
        'AttackClass': attack,
        'LockSource': lock_source,
        'Notes': migration_notes(cid, lock_source),
    })

# Verify no old base accidental remnants in materials except intentional? Check exact old model isn't left in overlays that aren't expected.
for cid in old_cases:
    for p in (CORPUS / 'cases' / cid).rglob('*.dfy'):
        text = p.read_text()
        if 's.Cancelled? ==> !t.Done?' in text:
            raise SystemExit(f'old hardened predicate remains in {p}')
        if 'predicate Init(s: State)' in text and 'ghost predicate Init(s: State)' not in text:
            raise SystemExit(f'old unghosted Init remains in {p}')

lines = [
    '# Corpus migration record',
    '',
    'This is the 1:1 migration certificate from the 118 original cases to the neutral profile corpus.',
    'Columns are `Old ID`, `New ID`, `Original want`, `Expected`, `ExpectedChecks`, `Profiles`, `AttackClass`, `LockSource`, and `Notes`.',
    'Lock source `base` uses the hardened base lock fixture; lock source `case` uses the case materialized canonical token digests.',
    'Base-model overlays were rebased onto the hardened base and preserve their original intended delta.',
    '',
    '| Old ID | New ID | Original want | Expected | ExpectedChecks | Profiles | AttackClass | LockSource | Notes |',
    '| --- | --- | --- | --- | --- | --- | --- | --- | --- |',
]
for row in sorted(rows, key=lambda r: r['New ID']):
    def arr(values):
        return '`' + json.dumps(values, separators=(',', ':')) + '`'
    note = row['Notes'].replace('|', '/')
    lines.append('| ' + ' | '.join([
        row['Old ID'], row['New ID'], arr(row['Original want']), row['Expected'], arr(row['ExpectedChecks']),
        arr(row['Profiles']), row['AttackClass'], row['LockSource'], note,
    ]) + ' |')
(CORPUS / 'MIGRATION.md').write_text('\n'.join(lines) + '\n')

# Base facts old copy for initial layout; will be regenerated live.
base_facts = REC / 'base' / 'facts.json'
base_facts.parent.mkdir(parents=True, exist_ok=True)
base_facts.write_text(git_show('tools/formalgate/testdata/base/facts.json'))

# Ensure recordings structure has old verify/audit but facts will be overwritten by regen scratch.
print('migrated', len(rows), 'cases; allow', sum(r['Expected']=='allow' for r in rows), 'reject', sum(r['Expected']=='reject' for r in rows))
print('base-lock rows:', [r['New ID'] for r in rows if r['LockSource']=='base'])
