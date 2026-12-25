// The test report of this project: writes the result of each test to $PL_TEST_REPORT.
import { readdirSync, writeFileSync } from 'node:fs';
import { relative, resolve } from 'node:path';
import { run } from 'node:test';

const files = readdirSync('test')
  .filter((name) => name.endsWith('.test.ts'))
  .map((name) => resolve('test', name));

const lines = [];
// For each file, the suite or test that is open at each level of nesting.
const open = new Map();
for await (const { type, data } of run({ files })) {
  if (type === 'test:stdout' || type === 'test:stderr') process.stderr.write(data.message);
  if (type === 'test:start') {
    if (!open.has(data.file)) open.set(data.file, []);
    open.get(data.file)[data.nesting] = { name: data.name, reported: false, failed: false };
  }
  if (type !== 'test:pass' && type !== 'test:fail') continue;

  const file = relative('.', data.file ?? data.name);
  if (files.includes(resolve(data.name))) {
    // The file itself is a test only if none of its tests ran.
    if (type === 'test:fail') lines.push(`error\t${file}`);
    continue;
  }
  if (type === 'test:fail') console.error(data.details.error);
  const skipped = data.skip !== undefined && data.skip !== false;
  let result = type === 'test:fail' ? 'failed' : skipped ? 'skipped' : 'passed';
  // It did not run, because of the suite around it.
  if (data.details.error?.failureType === 'cancelledByParent') result = 'error';

  const around = open.get(data.file).slice(0, data.nesting);
  if (data.details.type === 'suite') {
    // A suite is no test. It has a line only if no line of a test says what happened.
    const own = open.get(data.file)[data.nesting];
    if (type === 'test:fail' && !own.failed) result = 'error';
    else if (!skipped || own.reported) continue;
  }
  for (const outer of around) {
    outer.reported = true;
    if (result === 'failed' || result === 'error') outer.failed = true;
  }
  const names = [...around.map((outer) => outer.name), data.name];
  lines.push(`${result}\t${file} ${names.join(' ')}`);
}
writeFileSync(process.env.PL_TEST_REPORT, [...lines, 'complete', ''].join('\n'));
