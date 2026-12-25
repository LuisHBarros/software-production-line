// The test report of this project: writes the result of each test to $PL_TEST_REPORT.
// Node sends no events for the tests of a skipped suite, so
// the suite has one line, skipped, with its own ID.
import { readdirSync, writeFileSync } from 'node:fs';
import { relative, resolve } from 'node:path';
import { run } from 'node:test';

const files = readdirSync('test')
  .filter((name) => name.endsWith('.test.ts'))
  .map((name) => resolve('test', name));

function testId(file, names) {
  if (names.length === 1) return `${file} ${names[0]}`;
  const nested = `${file}::${JSON.stringify(names)}`;
  // Every top-level ID contains ".test.ts " and starts with "test/". If a
  // nested ID could read that way, put the file inside the list as well.
  // This also keeps a separator in a filename distinct from the real one.
  if (nested.includes('.test.ts ') || file.includes('::')) {
    return JSON.stringify([file, ...names]);
  }
  return nested;
}

// One run for each file: a test that a helper file declares then belongs to the test file that
// runs it, and the names by nesting are those of this file only.
async function report(path) {
  const lines = [];
  const file = relative('.', path);
  // The suite or test that is open at each level of nesting.
  const open = [];
  for await (const { type, data } of run({ files: [path] })) {
    if (type === 'test:stdout' || type === 'test:stderr') process.stderr.write(data.message);
    if (type === 'test:start') open[data.nesting] = { name: data.name, reported: false, failed: false };
    if (type !== 'test:pass' && type !== 'test:fail') continue;

    // A file event has no entryFile and points to the start of the file.
    // A real test can have exactly the same name as the running file.
    if (data.nesting === 0 && !data.entryFile && (data.line ?? 1) === 1 &&
        (data.column ?? 1) === 1 && resolve(data.name) === path) {
      if (type === 'test:fail') lines.push(`error\t${file}`);
      continue;
    }
    const { error } = data.details;
    if (type === 'test:fail') console.error(error);
    const skipped = data.skip !== undefined && data.skip !== false;
    let result = type === 'test:fail' ? 'failed' : skipped ? 'skipped' : 'passed';
    // It did not run, because of the suite around it or of its beforeEach. After a failed
    // afterEach it did run.
    if (error?.failureType === 'cancelledByParent' || error?.failureType === 'testTimeoutFailure') {
      result = 'error';
    }
    if (error?.failureType === 'hookFailed' && error.message.includes('beforeEach')) result = 'error';

    const around = open.slice(0, data.nesting);
    if (data.details.type === 'suite') {
      // A suite is no test. It has a line only if no line of a test says what happened.
      const own = open[data.nesting];
      if (type === 'test:fail' && !own.failed) result = 'error';
      else if (!skipped || own.reported) continue;
    }
    for (const outer of around) {
      outer.reported = true;
      if (result === 'failed' || result === 'error') outer.failed = true;
    }
    const names = [...around.map((outer) => outer.name), data.name];
    lines.push(`${result}\t${testId(file, names)}`);
  }
  return lines;
}

const lines = (await Promise.all(files.map(report))).flat();
writeFileSync(process.env.PL_TEST_REPORT, [...lines, 'complete', ''].join('\n'));
