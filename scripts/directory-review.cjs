// Read the two public registers only. Never visit directory URLs or links in responses.
const directory = require('../internal/dashboard/directory.json');
const planning = 'https://www.planning.data.gov.uk/entity.json?dataset=local-authority&period=all&limit=500';
const companies = 'https://data.companieshouse.gov.uk/doc/company/';

function evidence(id) {
  if (Number.isSafeInteger(id) && id > 0) return `https://www.planning.data.gov.uk/entity/${id}`;
  if (typeof id === 'string' && /^(?:[A-Z]{2}|\d{2})\d{6}$/.test(id)) {
    return `https://find-and-update.company-information.service.gov.uk/company/${id}`;
  }
  throw new Error('Invalid directory identity');
}

function field(value) {
  if (typeof value !== 'string' || !value.trim() || value.length > 250 || /[\p{Cc}\p{Cf}]/u.test(value)) {
    throw new Error('Invalid register field');
  }
  return value.trim().replace(/\s+/g, ' ');
}

function normal(name) {
  return name.toLowerCase().replace(/\./g, '').replace(/\bpublic limited company$/, 'plc')
    .replace(/\blimited$/, 'ltd').replace(/\blimited liability partnership$/, 'llp');
}

async function read(url, request, allowMissing = false) {
  const response = await request(url, { signal: AbortSignal.timeout(15000), redirect: 'error' });
  if (allowMissing && response.status === 404) return null;
  if (response.status !== 200) throw new Error('Register unavailable');
  const data = await response.json();
  if (!data) throw new Error('Empty register response');
  return data;
}

async function company(id, request) {
  const data = await read(`${companies}${id}.json`, request, true);
  if (data === null) return null;
  const record = data?.primaryTopic;
  if (record?.CompanyNumber !== id) throw new Error('Wrong company');
  return { name: field(record.CompanyName), status: field(record.CompanyStatus) };
}

function date(value) {
  if (value === '') return '';
  if (typeof value !== 'string' || !/^\d{4}-\d\d-\d\d$/.test(value)
    || new Date(value).toISOString().slice(0, 10) !== value) throw new Error('Invalid register date');
  return value;
}

async function authorities(request, today) {
  const data = await read(planning, request);
  // Expect one complete page (379 records in December 2026). Fail closed if
  // the API paginates, drops records en masse or returns a different dataset.
  if (!Array.isArray(data.entities) || data.count !== data.entities.length || data.count < 300 || data.count > 500
    || data.count_is_capped || data.links?.next) throw new Error('Incomplete council register');
  const records = new Map();
  for (const row of data.entities) {
    const id = row.entity;
    if (!Number.isSafeInteger(id) || id <= 0 || row.dataset !== 'local-authority' || records.has(id)) {
      throw new Error('Invalid council identity');
    }
    const start = date(row['start-date']);
    const end = date(row['end-date']);
    if (end && end < start) throw new Error('Inconsistent council dates');
    const status = start > today ? `Starts ${start}` : end && end <= today ? `Ended ${end}` : 'Active';
    records.set(id, { name: field(row.name), type: field(row['local-authority-type']), status });
  }
  if (![...records.values()].some(record => record.type === 'MD')) throw new Error('Missing district type');
  return records;
}

function compare(row, record) {
  if (!record) return { ...row, result: 'missing' };
  const result = normal(row.name) === normal(record.name) && record.status.toLowerCase() === 'active'
    ? 'matched' : 'changed';
  return { ...row, result, published_name: record.name, status: record.status };
}

async function review(entries = directory, request = fetch, today = new Date().toISOString().slice(0, 10)) {
  const tracked = new Map();
  for (const entry of entries) {
    const council = entry.sector === 'local-government';
    const id = council ? entry.planningID : entry.number;
    if (tracked.has(id) || typeof id !== (council ? 'number' : 'string')) throw new Error('Invalid directory entry');
    tracked.set(id, { id, name: field(entry.name), evidence: evidence(id), result: 'unavailable' });
  }
  const firms = [...tracked.values()].filter(row => typeof row.id === 'string');
  const councils = [...tracked.values()].filter(row => typeof row.id === 'number');
  if (!firms.length || !councils.length) throw new Error('Expected both directory registers');

  const candidates = [];
  const records = await authorities(request, today).catch(() => null);
  if (records) {
    for (const row of councils) tracked.set(row.id, compare(row, records.get(row.id)));
    for (const [id, record] of records) {
      if (!tracked.has(id) && record.type === 'MD' && record.status === 'Active') {
        candidates.push({ id, name: record.name, evidence: evidence(id) });
      }
    }
    candidates.sort((a, b) => a.id - b.id);
  }
  // Keep requests serial, and back off during a sustained service failure.
  let failures = 0;
  for (const row of firms) {
    try {
      tracked.set(row.id, compare(row, await company(row.id, request)));
      failures = 0;
    } catch {
      if (++failures === 3) break;
    }
  }
  // A service-wide 404 or an empty match set is not evidence of mass removals.
  for (const group of [firms, councils]) {
    if (!group.some(row => tracked.get(row.id).published_name)) {
      for (const row of group) tracked.set(row.id, row);
      if (group === councils) candidates.length = 0;
    }
  }
  return { checked_on: today, planning, tracked: [...tracked.values()], candidates };
}

if (require.main === module) {
  review().then(report => {
    const fs = require('node:fs');
    fs.writeFileSync('directory-review.json', JSON.stringify(report, null, 2) + '\n');
    const lines = ['## Monthly directory review', ''];
    for (const result of ['matched', 'changed', 'missing', 'unavailable']) {
      lines.push(`- ${report.tracked.filter(row => row.result === result).length} identities marked ${result}`);
    }
    const unavailable = report.tracked.filter(row => row.result === 'unavailable');
    const counts = unavailable.some(row => typeof row.id === 'number')
      ? 'Council discovery unavailable' : `${report.candidates.length} candidate metropolitan district councils`;
    lines.push(`- ${counts}`, '', 'See directory-review.json for individual results and evidence.');
    for (const row of unavailable) lines.push(`- Unavailable or unchecked [${row.id}](${row.evidence})`);
    console.log(lines.join('\n'));
    if (process.env.GITHUB_STEP_SUMMARY) fs.appendFileSync(process.env.GITHUB_STEP_SUMMARY, lines.join('\n') + '\n');
    if (unavailable.length) process.exitCode = 1;
  });
}

module.exports = { review, evidence };
