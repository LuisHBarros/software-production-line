// The test report of this project: writes the result of each test to $PL_TEST_REPORT.
import { readdirSync, writeFileSync } from 'node:fs';
import { relative, resolve } from 'node:path';
import { run } from 'node:test';

const files = readdirSync('test')
  .filter((name) => name.endsWith('.test.ts'))
  .map((name) => resolve('test', name));

const lines = [];
for await (const { type, data } of run({ files })) {
  if (type === 'test:stdout' || type === 'test:stderr') process.stderr.write(data.message);
  // A test has the result of the tests inside it.
  if ((type !== 'test:pass' && type !== 'test:fail') || data.nesting > 0) continue;

  const file = relative('.', data.file ?? data.name);
  if (files.includes(resolve(data.name))) {
    // The file itself is a test only if none of its tests ran.
    if (type === 'test:fail') lines.push(`error\t${file}`);
    continue;
  }
  if (type === 'test:fail') console.error(data.details.error);
  const skipped = data.skip !== undefined && data.skip !== false;
  const result = type === 'test:fail' ? 'failed' : skipped ? 'skipped' : 'passed';
  lines.push(`${result}\t${file} ${data.name}`);
}
writeFileSync(process.env.PL_TEST_REPORT, [...lines, 'complete', ''].join('\n'));
