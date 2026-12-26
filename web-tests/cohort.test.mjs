import { test } from 'node:test';
import assert from 'node:assert/strict';
import { journeys, report, cohorts } from '../docs/path.js';

test('each segment and window partitions the same journey counts as the funnel', () => {
  const users = journeys();
  for (const segment of ['all','free','pro']) {
    const full = report(users, segment, 72);
    for (const hours of [1,2,3,4,5,6,7,8,9,10,12,24,48,72]) {
      const current = report(users, segment, hours);
      for (let step=0;step<4;step++) {
        const dots = cohorts(users, segment, hours, step);
        assert.equal(dots.length, full[0].n);
        assert.equal(dots.filter(x=>x.status==='within').length,current[step].n);
        assert.equal(dots.filter(x=>x.status==='late').length,full[step].n-current[step].n);
        assert.equal(dots.filter(x=>x.status==='absent').length,full[0].n-full[step].n);
        for (const dot of dots) assert.equal(dot.plan,users[dot.id-1].segment);
      }
    }
  }
});

test('inclusive window and invalid ordering', () => {
  const users = [[20,80],[20,81],[20,19],[20]].map(times=>({segment:'free',times}));
  assert.deepEqual(cohorts(users,'all',1,1).map(x=>x.status),['within','late','absent','absent']);
});
