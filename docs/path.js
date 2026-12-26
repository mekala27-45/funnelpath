/* The fixture mirrors demo() in cmd/funnelpath/main.go. Each user has a
   single view. Record one time per step, so duplicate rows have no effect. */
const labels = ['View', 'Signup', 'Activate', 'Purchase'];
const baseline = [null, .82, .78, .62];
const windows = [1,2,3,4,5,6,7,8,9,10,12,24,48,72];
const pct = x => x == null ? 'N/A' : (100*x).toFixed(1) + '%';
const attr = id => document.getElementById(id);

export function journeys() {
  return Array.from({length:240}, (_,i) => {
    const pro = i % 3 === 0;
    const times = [i % 60];
    if (pro || i % 10 < 7) {
      times.push(30 + i % 90);
      if (i % 10 < (pro ? 8 : 4)) {
        times.push(times[1] + 60 + i % 180);
        if (Math.floor(i/10) % 10 < 6) times.push(times[2] + 120 + i % 240);
      }
    }
    return {segment: pro ? 'pro' : 'free', times};
  });
}

export function report(users, segment, hours) {
  if (!['free','pro','all'].includes(segment) || !windows.includes(hours)) {
    throw new Error('Unknown segment or window');
  }
  const totals = labels.map(() => 0);
  for (const {segment:plan,times} of users) {
    if (segment !== 'all' && plan !== segment) continue;
    for (let i=0; i<times.length; i++) {
      if (times[i] - times[0] > hours*60 || (i && times[i] < times[i-1])) break;
      totals[i]++;
    }
  }
  return totals.map((n,i) => {
    const previous = i ? totals[i-1] : 0;
    const rate = previous ? n / previous : null;
    return {n, lost:i ? previous-n : 0, rate, share:totals[0] ? n/totals[0] : 0,
      delta:hours === 72 && rate != null ? 100*(rate - baseline[i]) : null};
  });
}

function element(tag, content, style) {
  const item = document.createElement(tag);
  if (content != null) item.textContent = content;
  if (style) item.className = style;
  return item;
}

function bandFor(label, i) {
  const button = element('button', null, 'band');
  const name = element('span', null, 'name');
  name.append(element('small','0'+(i+1)),label);
  const svg = document.createElementNS('http://www.w3.org/2000/svg','svg');
  svg.setAttribute('viewBox','0 0 200 100');
  svg.setAttribute('preserveAspectRatio','none');
  svg.setAttribute('aria-hidden','true');
  const shape = document.createElementNS(svg.namespaceURI,'polygon');
  svg.append(shape);
  const amount = element('strong',null,'amount');
  const exit = element('span',null,'exit');
  button.append(name,svg,amount,exit);
  return {button, shape, amount, exit};
}

// Each marker keeps its original fixture number across segment filters.
// Reuse the ordered funnel rule for each journey, including the boundary.
export function cohorts(users, segment, hours, step) {
  if (!Number.isInteger(step) || !labels[step]) throw new Error('Unknown step');
  return users.flatMap((user, i) => {
    if (segment !== 'all' && user.segment !== segment) return [];
    const within = report([user], 'all', hours)[step].n;
    const later = !within && report([user], 'all', 72)[step].n;
    return [{id:i+1, plan:user.segment, times:user.times, status:within?'within':later?'late':'absent'}];
  });
}

function plot(users, segment, hours, step) {
  const items = cohorts(users, segment, hours, step);
  const names = {within:'In window', late:'Later by 72h', absent:'Not reached by 72h'};
  const markers = items.map(item => element('i', null, item.status));
  attr('people').replaceChildren(...markers);
  const key = attr('key');
  key.replaceChildren();
  for (const [status, label] of Object.entries(names)) {
    const count = items.filter(item => item.status === status).length;
    key.append(element('span', count+' '+label, status));
  }
  const late = items.filter(item => item.status === 'late').length;
  attr('cohort-summary').textContent = labels[step]+' · '+hours+'h · '+items.length+
    ' journeys. '+late+' reached this step after the cutoff but within 72 hours.';
  const input = attr('person');
  input.max = String(items.length);
  const last = items.findIndex(item => item.id === Number(input.dataset.journey));
  input.value = String(1 + (last < 0 ? Math.max(0, items.findIndex(item => item.status === 'late')) : last));
  function inspect() {
    const index = input.valueAsNumber-1;
    const item = items[index];
    input.dataset.journey = String(item.id);
    markers.forEach((mark, i) => mark.classList.toggle('pointer', i === index));
    const route = item.times.map((t,i) => labels[i]+' +'+(t-item.times[0])+'m').join(' → ');
    const text = '#'+item.id+' · '+item.plan+' · '+names[item.status]+' · '+route;
    attr('route').textContent = text;
    input.setAttribute('aria-valuetext', text);
  }
  input.oninput = inspect;
  inspect();
}

function start() {
  const users = journeys();
  const selector = attr('hours');
  for (const n of windows) selector.add(new Option(n === 1 ? '1 hour' : n+' hours',n));
  const bands = labels.map(bandFor);
  const controls = [...document.querySelectorAll('[data-segment]')];
  let segment = 'all', hours = 72, step = 2;

  function render(update=true) {
    const rows = report(users, segment, hours);
    const started = rows[0].n;
    selector.value = hours;
    attr('switch').textContent = hours === 72 ? 'Try 6 hours' : 'Restore 72 hours';
    attr('summary').textContent = rows[3].n+' of '+started+' people purchased within '
      + hours+(hours === 1 ? ' hour' : ' hours')+' ('+pct(rows[3].share)+').';
    for (const b of controls) b.setAttribute('aria-pressed',String(b.dataset.segment===segment));
    attr('rows').replaceChildren();
    rows.forEach(({n,share,rate,lost},i) => {
      const {button,shape,amount,exit} = bands[i];
      const top = 100*(i ? rows[i-1].share : share), bottom = 100*share;
      shape.setAttribute('points',[100-top,0,100+top,0,100+bottom,100,100-bottom,100].join(' '));
      amount.textContent = n;
      amount.classList.toggle('empty', !n);
      exit.replaceChildren();
      if (i) exit.append(String(lost),element('small',rate == null ? 'N/A' : pct(1-rate)));
      else exit.append(element('small','Start'));
      button.setAttribute('aria-pressed',String(step === i));
      button.setAttribute('aria-label',labels[i]+', '+n+' users'+(i ? ', '+lost+' dropped' : ''));
      const tr = element('tr',null,step===i ? 'active' : '');
      const title = element('th',labels[i]);
      title.scope = 'row';
      tr.append(title,element('td',n),element('td',pct(share)),element('td',i ? pct(rate) : '–'),
        element('td',!i ? '–' : rate == null ? 'N/A' : pct(1-rate)));
      attr('rows').append(tr);
    });
    plot(users,segment,hours,step);
    const current = rows[step];
    const prev = step ? rows[step-1].n : 0;
    attr('step-number').textContent = 'Step 0'+(step+1)+' / 04';
    attr('selected').textContent = step ? labels[step-1]+' → '+labels[step] : 'First view';
    attr('ratio').textContent = step ? pct(current.rate) : started+' people';
    attr('explain').textContent = !step ? 'Each person enters once. Their first view starts the clock.'
      : prev ? current.n+' of '+prev+' reached this step. '+current.lost+' did not reach it within the window.'
      : 'Nobody reached the previous step in time. There is no conversion rate to calculate.';
    const chart = attr('comparison');
    chart.replaceChildren();
    for (const plan of ['free','pro']) {
      const cohort = report(users,plan,hours);
      const rate = step ? cohort[step].rate : cohort[0].n/users.length;
      const label = plan==='pro' ? 'Pro' : 'Free';
      const line = element('div',label+(step?' plan':' share of all views'),'plan');
      line.append(element('b',pct(rate)));
      chart.append(line);
      if (rate != null) {
        const meter = element('meter');
        meter.value = rate;
        meter.setAttribute('aria-label',label+' '+(step ? 'conversion' : 'share'));
        chart.append(meter);
      }
    }
    const d = current.delta;
    attr('flag').textContent = !step ? 'The first view is the starting count. There is no previous step.'
      : d == null ? 'The baseline covers 72 hours. Restore that window to compare rates.'
      : Math.abs(d).toFixed(1)+' percentage points '+(d<0 ? 'below' : 'above')+' the '+pct(baseline[step])
        +' baseline. '+(Math.abs(d)>=5 ? 'This clears the 5-point size threshold.' : 'The gap is under 5 points.')
        +' The Go report also tests for sampling noise.';
    const max = Math.max(...rows.map(r=>r.lost));
    const biggest = labels.filter((_,i)=>i && rows[i].lost===max);
    attr('largest').textContent = !max ? 'Everyone reached purchase.'
      : biggest.length>1 ? new Intl.ListFormat('en').format(biggest)+' tied for the largest drop at '+max+' people each.'
      : biggest[0]+' had the largest drop. '+max+' people did not reach that step in time.';
    const link = '#'+segment+'/'+hours+'/'+labels[step].toLowerCase();
    attr('fallback').href = link;
    attr('fallback').hidden = true;
    attr('share').textContent = 'Copy link to this view';
    if (update) history.replaceState(null,'',link);
  }

  function open() {
    const [plan,time,name] = location.hash.slice(1).split('/');
    const i = labels.findIndex(l=>l.toLowerCase()===name);
    if (['all','pro','free'].includes(plan) && windows.includes(Number(time)) && i>=0) {
      segment=plan; hours=Number(time); step=i;
    }
    render(false);
  }
  for (const b of controls) b.onclick = () => { segment=b.dataset.segment; render(); };
  attr('late-example').onclick = () => {
    hours=6;
    step=3;
    delete attr('person').dataset.journey;
    render();
    attr('person').focus();
  };
  selector.onchange = () => { hours=Number(selector.value); render(); };
  attr('switch').onclick = () => { hours=hours===72 ? 6 : 72; render(); };
  attr('share').onclick = async () => {
    const target = attr('fallback').href;
    try {
      await navigator.clipboard.writeText(target);
      if (attr('fallback').href === target) attr('share').textContent = 'Link copied';
    } catch {
      attr('fallback').hidden = false;
    }
  };
  bands.forEach(({button},i)=>{
    button.onclick = () => { step=i; render(); };
    attr('bands').append(button);
  });
  window.addEventListener('hashchange',open);
  open();
}
if (typeof document !== 'undefined') start();
