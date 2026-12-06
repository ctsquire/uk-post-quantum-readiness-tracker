// Prepare one append-only register change from a reviewed ODS import.
const fs = require('node:fs');
const path = require('node:path');

const decisionsDir = 'data/nhs-discovery';
const trustFile = 'data/organisations/nhs-trusts.json';
const ods = 'https://directory.spineservices.nhs.uk/ORD/2-0-0/organisations/';
const readJSON = file => JSON.parse(fs.readFileSync(file, 'utf8'));

function checkCode(code) {
  if (typeof code !== 'string' || !/^[A-Z0-9]+$/.test(code)) throw new Error('Invalid ODS code');
  return code;
}

function checkURL(value) {
  const url = new URL(value);
  if (url.protocol !== 'https:' || url.username || url.password) throw new Error('Expected public HTTPS evidence');
}

// The filename is the stable ODS code. Validate every decision before making any requests.
function loadDecisions(dir = decisionsDir) {
  const decisions = new Map();
  for (const file of fs.readdirSync(dir).filter(name => name.endsWith('.json'))) {
    const code = checkCode(path.basename(file, '.json'));
    const decision = readJSON(path.join(dir, file));
    const { date, name, status, finding, sources, website } = decision;
    if (!name?.trim() || !finding?.trim() || !/^\d{4}-\d{2}-\d{2}$/.test(date)
      || new Date(date).toISOString().slice(0, 10) !== date) throw new Error(`Invalid decision for ${code}`);
    if (!['verified', 'unresolved', 'excluded'].includes(status)) throw new Error(`Unknown status for ${code}`);
    if (!Array.isArray(sources) || !sources.includes(ods + code)) throw new Error(`Missing ODS evidence for ${code}`);
    sources.forEach(checkURL);
    if (status === 'verified') {
      if (!website?.host || !sources.includes(website.source)) throw new Error(`Missing website evidence for ${code}`);
      const allowed = ['host', 'source', 'operator', 'operator_source', 'note', 'shared'];
      if (Object.keys(website).some(key => !allowed.includes(key))
        || (website.shared !== undefined && typeof website.shared !== 'boolean')
        || Boolean(website.operator) !== Boolean(website.operator_source)
        || (website.operator && !sources.includes(website.operator_source))) throw new Error(`Invalid website attribution for ${code}`);
    } else if (website !== undefined) {
      throw new Error(`Only a verified decision may propose a website for ${code}`);
    }
    decisions.set(code, decision);
  }
  return decisions;
}

function newTrusts(report) {
  const trusts = new Map();
  for (const candidate of report.new) {
    const [, code] = /^ODS ([A-Z0-9]+)$/.exec(candidate.register.identifier) || [];
    if (!code || trusts.has(code) || candidate.register.url !== ods + code || !candidate.name?.trim()) {
      throw new Error('Invalid or duplicate new trust in the NHS import');
    }
    trusts.set(code, candidate);
  }
  return trusts;
}

function checkRegister(decisions, sector) {
  const listed = new Set(sector.organisations.map(org => org.register.identifier));
  for (const [code, decision] of decisions) {
    if (listed.has('ODS ' + code) !== (decision.status === 'verified')) {
      throw new Error(`Register membership disagrees with the discovery decision for ${code}`);
    }
  }
}

function prepare(report, code, decisions, registerFile = trustFile) {
  const candidate = newTrusts(report).get(checkCode(code));
  const decision = decisions.get(code);
  if (!decision) throw new Error(`No review decision for ${code}`);
  if (decision.status !== 'verified') return false;
  const sector = readJSON(registerFile);
  if (sector.organisations.some(org => org.register.identifier === 'ODS ' + code)) return false;
  if (!candidate || candidate.name !== decision.name) throw new Error('Recheck eligibility and legal name against the current import');
  const entry = {
    ...candidate,
    endpoints: [{ ...decision.website, role: 'website' }],
    mail_domains: [],
  };
  // Leave curated names, sharing, operator evidence, ordering and mail choices intact.
  // The normal cross-sector validator checks the proposed addition before review.
  sector.organisations.push(entry);
  const temporary = fs.mkdtempSync(path.join(path.dirname(registerFile), '.discovery-'));
  try {
    const file = path.join(temporary, path.basename(registerFile));
    fs.writeFileSync(file, JSON.stringify(sector, null, 2) + '\n');
    fs.renameSync(file, registerFile);
  } finally {
    fs.rmSync(temporary, { recursive: true, force: true });
  }
  return true;
}

if (require.main === module) {
  const [command, reportFile, code] = process.argv.slice(2);
  const decisions = loadDecisions();
  if (command === 'prepare' && code) prepare(readJSON(reportFile), code, decisions);
  else if (command === 'check') checkRegister(decisions, readJSON(trustFile));
  else throw new Error('Usage: nhs-discovery.cjs check | prepare REPORT CODE');
}
module.exports = { loadDecisions, newTrusts, checkRegister, prepare };
