import assert from 'node:assert/strict';
import { test } from 'node:test';

import * as duration from '../src/duration.ts';

test('parse adds hours, minutes and seconds', () => {
  assert.equal(duration.parse('1h30m5s'), 5405);
});
