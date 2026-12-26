import importlib.util,subprocess,tempfile,os
from pathlib import Path
s=importlib.util.spec_from_file_location('impact',Path(__file__).with_name('next-package-impact.py'));m=importlib.util.module_from_spec(s);s.loader.exec_module(m)
checks=0
def raw(path,status=b'M',before=b'100644',after=b'100644'):
 old=b'0'*40 if status==b'A' else b'a'*40;new=b'0'*40 if status==b'D' else b'b'*40
 return b':'+before+b' '+after+b' '+old+b' '+new+b' '+status+b'\0'+path+b'\0'
def expect(data,result):
 global checks
 assert m.classify(data)[:2]==result;checks+=1
def reject(data):
 global checks
 try:m.classify(data)
 except AssertionError:checks+=1;return
 raise AssertionError('Uncertain diff accepted')
test=raw(b'internal/gui/tests/proto-menu-overflow.test.cjs');expect(test,(False,False));expect(b'',(False,False))
ci=b''.join(raw(p) for p in sorted(m.CI));expect(ci,(True,False));expect(ci+test,(True,False));expect(ci+raw(b'go.mod'),(True,True))
for p in m.CI:
 expect(raw(p,b'A',b'000000'),(True,False));reject(raw(p,b'D',after=b'000000'))
# Default local build tags are reviewed build controls. They do not change
# the native workflow's explicit tags or authorize a release by themselves.
expect(raw(b'Makefile'),(True,False))
expect(raw(b'Makefile')+raw(b'internal/update/distribution_next.go'),(True,True))
reject(raw(b'Makefile',after=b'100755'))
reject(raw(b'Makefile.extra'))
expect(raw(b'build/darwin/Info.plist'),(True,False))
for p in [b'build/darwin/Info.plist.extra',b'docs/upstream-tracking.md.extra',b'internal/update/attest_root.json.extra']:
 reject(raw(p))
# These exact UI gate controls package but never publish by themselves.
for p in [b'.github/workflows/test-ui.yml',b'build/ui-test-shard.mjs',b'build/ui-test-shard.test.mjs']:
 expect(raw(p),(True,False));expect(raw(p)+test,(True,False))
for p in [b'build/ui-test-shard-helper.mjs',b'build/ui-test-shard.test.mjs.extra',b'.github/workflows/test-ui-other.yml',b'internal/gui/tests/fixtures/browser-activity.cjs.extra']:
 reject(raw(p))
for p in [b'main.go',b'internal/gui/web.go',b'internal/gui/assets/app.js',b'build/windows/winres.json',b'go.mod',b'go.sum',b'LICENSE']:
 expect(raw(p),(True,True))
expect(raw(b'internal/new.go',b'A',b'000000'),(True,True));expect(raw(b'internal/old.go',b'D',after=b'000000'),(True,True))
for p in [b'build/unknown.py',b'.github/workflows/other.yml',b'internal/gui/tests/unknown.cjs',b'internal/gui/tests/a.test.cjs/evil',b'internal/gui/tests/a.test.cjs.extra']:
 reject(raw(p))
# A synchronized source tree includes standalone embedded modules, literal
# dictionaries and the registered built-in Go plugins, not only app.js.
for p in sorted(m.PRODUCT_FILES) + [b'plugins/routing/routing.go',b'third_party/jsonschema/loader.go',
 b'internal/gui/assets/plugins/routing/client.js',b'internal/browserext/ext/cdp.js',
 b'third_party/jsonschema/metaschemas/draft-07/schema',b'internal/gui/trayflap/active.png']:
 for status,before,after in [(b'M',b'100644',b'100644'),(b'A',b'000000',b'100644'),(b'D',b'100644',b'000000')]:
  expect(raw(p,status,before,after),(True,True))
 reject(raw(p,after=b'100755'));reject(raw(p,b'T',after=b'120000'))
# Executable CI scripts retain their exact mode. Only the pinned overlay's
# reviewed addition is allowed; arbitrary executables remain rejected.
for p in sorted(m.EXECUTABLE_CI):
 expect(raw(p,before=b'100755',after=b'100755'),(True,False))
 if p in m.EXECUTABLE_ADDITIONS:expect(raw(p,b'A',b'000000',b'100755'),(True,False))
 else:reject(raw(p,b'A',b'000000',b'100755'))
 reject(raw(p,before=b'100755',after=b'100644'))
 reject(raw(p,b'D',b'100755',b'000000'))
reject(raw(b'build/unknown.sh',before=b'100755',after=b'100755'))
reject(raw(b'build/darwin/footprint-overlay.sh.extra',b'A',b'000000',b'100755'))
reject(raw(b'build/darwin/other.sh',b'A',b'000000',b'100755'))
# Fixture-only changes require validation/packaging but never authorize a
# release; embedded test-looking resource files still take the product path.
for p in sorted(m.FIXTURES) + [b'internal/redact/testdata/eval-model.json',
 b'internal/gui/testdata/page-plugin/page/app.js',b'internal/agent/testdata/helper.go',
 b'lazyre_test.go',b'plugins/routing/routing_test.go',b'third_party/jsonschema/loader_test.go']:
 for status,before,after in [(b'M',b'100644',b'100644'),(b'A',b'000000',b'100644'),(b'D',b'100644',b'000000')]:
  regression=raw(p,status,before,after)
  expect(regression,(True,False));expect(regression+raw(b'internal/gui/pagebridge.js'),(True,True))
 reject(raw(p,after=b'100755'))
expect(raw(b'internal/gui/assets/testdata/helper.go'),(True,True))
for p in [b'internal/gui/pagebridge.js.extra',b'internal/redact/zhdict.txt.extra',b'internal/redact/unknown.txt',
 b'internal/gui/tests/fixtures/caller-keys.cjs.extra',b'internal/gui/tests/fixtures/unknown.cjs',
 b'internal/gui/testdata.extra/input.json',b'plugins/routing/unknown.js',b'site/unknown.js',
 b'third_party/unknown/go.mod',b'.github/workflows/test-new.yml',b'internal/pii/guard/kernel_unknown.s']:
 reject(raw(p))
# Separately deployed site inputs and reviewed references do not publish native
# bytes. They must also remain accepted beside a real product change.
for p in sorted(m.DOCS | m.SITE_FILES) + [b'site/worker.test.mjs',b'site/public/docs/en/agents.html',
 b'site/public/icons/agent.svg',b'site/public/img/panel.png']:
 for status,before,after in [(b'M',b'100644',b'100644'),(b'A',b'000000',b'100644'),(b'D',b'100644',b'000000')]:
  reference=raw(p,status,before,after)
  expect(reference,(False,False));expect(reference+raw(b'internal/gui/pagebridge.js'),(True,True))
 reject(raw(p,after=b'100755'))
# Go regressions are build inputs, but never authorize publication alone.
for status,before,after in [(b'M',b'100644',b'100644'),(b'A',b'000000',b'100644'),(b'D',b'100644',b'000000')]:
 regression=raw(b'internal/gateway/codex_input_numbers_test.go',status,before,after)
 expect(regression,(True,False))
 expect(regression+raw(b'internal/gateway/codex_backend.go'),(True,True))
for p in [b'internal/test.go.extra',b'internal/foo_test.go/evil',b'internal//foo_test.go']:
 reject(raw(p))
reject(raw(b'internal/gateway/a_test.go',after=b'100755'))
for data in [raw(b'internal/gui/tests/a.test.cjs',after=b'100755'),raw(b'main.go',b'T',after=b'120000'),b'bad',raw(b'a',status=b'R'),raw(b'a\nb'),raw(b''),raw(b'internal/../secret.go')]:reject(data)

# New feature regressions and their required design references accompany a
# product release. Alone, all M/A/D forms remain non-publishing inputs.
for p in [b'internal/gui/tests/codex-auth-export.test.cjs',b'docs/subsystems/providers-accounts.md',b'AGENTS.md',b'README.md',b'README.zh-CN.md',b'internal/gui/tests/README.md']:
 for status,before,after in [(b'M',b'100644',b'100644'),(b'A',b'000000',b'100644'),(b'D',b'100644',b'000000')]:
  reference=raw(p,status,before,after)
  expect(reference,(False,False))
  expect(reference+raw(b'internal/gui/assets/app.js'),(True,True))
 reject(raw(p,after=b'100755'))
for p in [b'docs/subsystems/a.md/evil',b'docs/unknown.md',b'internal/gui/tests/unknown.md']:
 reject(raw(p))
# The plugin host is embedded; its source-driven callback fixture is a test
# input. Both need validation/packaging, neither grants publication permission.
for p in [b'internal/plugin/host.js',b'internal/plugin/testdata/oauth_callback.cjs']:
 for status,before,after in [(b'M',b'100644',b'100644'),(b'A',b'000000',b'100644'),(b'D',b'100644',b'000000')]:
  expect(raw(p,status,before,after),(True,False))
 reject(raw(p,after=b'100755'))
 reject(raw(p,b'T',after=b'120000'))
reject(raw(b'internal/plugin/host.js.extra'))
# The integrated upstream tree classifies arbitrary testdata as regression
# inputs. These neighboring fixture paths now follow that same rule.
for p in [b'internal/plugin/testdata/unknown.cjs',b'internal/plugin/testdata/oauth_callback.cjs/evil']:
 expect(raw(p),(True,False))
expect(raw(b'internal/plugin/host.js')+raw(b'internal/gui/pagebridge.js'),(True,True))
expect(raw(b'internal/plugin/host.js')+raw(b'internal/plugin/testdata/oauth_callback.cjs',b'A',b'000000')+raw(b'internal/plugin/oauth_callback_test.go',b'A',b'000000')+raw(b'docs/subsystems/provider-plugins.md'),(True,False))
with tempfile.TemporaryDirectory(prefix='impact-git.') as d:
 def git(*args):return subprocess.check_output(['git',*args],cwd=d,stderr=subprocess.PIPE)
 git('init','-q');p=Path(d)/'internal/gui/tests/a.test.cjs';p.parent.mkdir(parents=True);p.write_text('old\n');git('add','.');before=git('write-tree').decode().strip();p.write_text('new\n');git('add','.');after=git('write-tree').decode().strip();expect(git('diff','--raw','--no-abbrev','-z','--no-renames',before,after,'--'),(False,False))
 p=Path(d)/'go.mod';p.write_text('module synthetic\n');git('add','.');after=git('write-tree').decode().strip();expect(git('diff','--raw','--no-abbrev','-z','--no-renames',before,after,'--'),(True,True))
# Directory embeds consume test-looking filenames as product bytes. Exercise
# real Git M/A/D evidence, alone and mixed with a genuine regression input.
with tempfile.TemporaryDirectory(prefix='impact-embed-git.') as d:
 def git(*args):return subprocess.check_output(['git',*args],cwd=d,stderr=subprocess.PIPE)
 git('init','-q')
 for root in ['internal/gui/assets','internal/omarchy/widget']:
  for status in ['M','A','D']:
   p=Path(d)/root/(status+'_test.go');p.parent.mkdir(parents=True,exist_ok=True)
   if status!='A':p.write_text('old resource bytes\n')
   git('add','.');before=git('write-tree').decode().strip()
   if status=='D':p.unlink()
   else:p.write_text('new resource bytes\n')
   git('add','.');after=git('write-tree').decode().strip()
   delta=git('diff','--raw','--no-abbrev','-z','--no-renames',before,after,'--')
   expect(delta,(True,True))
   expect(delta+raw(b'internal/gateway/numbers_test.go',b'A',b'000000'),(True,True))
   expect(delta+test,(True,True))
# Pinned upstream additions. Unknown neighbors still require review.
for path in [b'internal/gui/traylinux/bird-16.png', b'internal/provider/opencode_prompt_2.4.4.txt', b'internal/signinpage/magpie.svg']:
 expect(raw(path,b'A',b'000000'),(True,True))
 reject(raw(path+b'.extra'))
for path in [b'internal/gui/tests/model-sheet.cjs',b'build/darwin/magpie.entitlements',b'native/privacy-filter/pf-serve.cpp']:
 expect(raw(path),(True,False))
expect(raw(b'site/deck/main.js'),(False,False))
reject(raw(b'.agents/setup',b'A',b'000000',b'100755'))
reject(raw(b'internal/gui/traylinux/unknown.png'))
# The app embeds the site's comments and the offline artifact libraries.
for path in [b'site/embed.go',b'site/linkcomments.js',b'internal/artifact/libs/chart.js.gz',
             b'internal/artifact/templates/docs.html',b'internal/gui/trayloop/loop-11.png',
             b'third_party/clipboard/clipboard.go',b'third_party/govalidator/go.mod']:
 expect(raw(path,b'A',b'000000'),(True,True))
 reject(raw(path+b'.old'))
expect(raw(b'site/linkcomments.browser.mjs'),(False,False))
expect(raw(b'internal/gui/tests/page-going.cjs'),(True,False))
expect(raw(b'internal/agent/testdata/cursorcli/cursor-agent',b'A',b'000000',b'100755'),(True,False))
reject(raw(b'internal/agent/testdata/cursorcli/other',b'A',b'000000',b'100755'))
reject(raw(b'internal/gui/trayloop/loop-12.png'))
reject(raw(b'internal/artifact/libs/unknown.js.gz'))
# Exercise real main output semantics against synthetic git evidence, no repository credentials.
with tempfile.TemporaryDirectory(prefix='impact-main.') as d:
 oldenv=dict(os.environ);realgit=m.git;head='b'*40
 try:
  released='a'*40
  before='c'*40  # An earlier push contains the unpublished product change.
  os.environ.update(GITHUB_REPOSITORY='xue-ding-e/Magpie-Next',GITHUB_SHA=head,GITHUB_REF='refs/heads/main',RELEASED_SHA=released,BEFORE_SHA=before,MANUAL_PUBLISH='false')
  def mockgit(*args):
   if args[0]=='rev-parse':return (head+'\n').encode()
   if args[0] in ('status','cat-file'):return b''
   if args[0]=='diff':
    if args[-3]==released:return raw(b'internal/gui/assets/app.js')+test
    if args[-3]==before:return test
    if args[-3]==head:return b''
   raise AssertionError('Unexpected Git call')
  m.git=mockgit
  for event,manual,published in [('push','false','true'),('workflow_dispatch','false','false'),('workflow_dispatch','true','true')]:
   out=Path(d)/f'{event}-{manual}';os.environ.update(GITHUB_EVENT_NAME=event,MANUAL_PUBLISH=manual,GITHUB_OUTPUT=str(out));m.main();assert out.read_text()==f'package=true\npublish={published}\n';checks+=1
  out=Path(d)/'already-released'
  os.environ.update(GITHUB_EVENT_NAME='push',RELEASED_SHA=head,GITHUB_OUTPUT=str(out))
  m.main();assert out.read_text()=='package=false\npublish=false\n';checks+=1
  for bad in ['', '0'*40,'not-a-sha']:
   out=Path(d)/'rejected';os.environ.update(GITHUB_EVENT_NAME='push',RELEASED_SHA=bad,GITHUB_OUTPUT=str(out))
   try:m.main()
   except AssertionError:assert not out.exists();checks+=1
   else:raise AssertionError('Invalid before accepted')
 finally:os.environ.clear();os.environ.update(oldenv);m.git=realgit
print(checks,'synthetic impact checks passed, including real Git trees and main output gates')
