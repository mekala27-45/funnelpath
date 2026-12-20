import test from 'node:test';
import assert from 'node:assert/strict';
import {journeys,report} from '../docs/path.js';

const users = journeys();
const counts = (plan, hours) => report(users,plan,hours).map(r=>r.n);
test('default funnel matches the 72-hour Go demo',()=>{
  assert.deepEqual(counts('all',72),[240,192,128,86]);
  assert.deepEqual(counts('free',72),[160,112,64,43]);
  assert.deepEqual(counts('pro',72),[80,80,64,43]);
  assert.equal(report(users,'all',72)[2].delta.toFixed(1),'-11.3');
});
test('shorter windows use the original view and have no matching baseline',()=>{
  assert.deepEqual(counts('all',6),[240,192,128,32]);
  assert.equal(report(users,'free',6)[2].delta,null);
  assert.equal(report(users,'all',1)[3].rate,null);
  assert.deepEqual(report([{times:[40,75,100,101]}],'all',1).map(r=>r.n),[1,1,1,0]);
});
test('cohorts partition users for each window and counts never decrease as time increases',()=>{
  let before = [0,0,0,0];
  for (const h of [1,2,3,4,5,6,7,8,9,10,12,24,48,72]) {
    const rows = counts('all',h);
    const free=counts('free',h), pro=counts('pro',h);
    rows.forEach((n,i)=>{
      assert.equal(n,free[i]+pro[i]);
      assert.ok(n>=before[i] && n<=(rows[i-1]??240));
    });
    before = rows;
  }
});
