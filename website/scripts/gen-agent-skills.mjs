#!/usr/bin/env node

import { createHash } from 'node:crypto';
import { existsSync, mkdirSync, readFileSync, readdirSync, writeFileSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const __dirname = dirname(fileURLToPath(import.meta.url));
const REPO_ROOT = resolve(__dirname, '../..');

const SKILLS_DIR = resolve(
  process.argv[2] ??
    process.env.GPLAY_SKILLS_DIR ??
    join(REPO_ROOT, '..', 'google-play-cli-skills', 'skills'),
);

const OUT = resolve(__dirname, '../public/.well-known/agent-skills/index.json');

const RAW_BASE =
  'https://raw.githubusercontent.com/PollyGlot/google-play-cli-skills/main/skills';

const FOUNDATION = 'gplay-cli-usage';

function frontmatterField(text, key) {
  const fm = text.match(/^---\r?\n([\s\S]*?)\r?\n---/);
  if (!fm) throw new Error('missing frontmatter');
  const lines = fm[1].split(/\r?\n/);
  const at = lines.findIndex((l) => l.startsWith(`${key}:`));
  if (at < 0) throw new Error(`missing frontmatter key: ${key}`);
  const raw = lines[at].slice(key.length + 1).trim();
  if (/^[>|]/.test(raw)) {
    throw new Error(`unsupported block scalar for frontmatter key: ${key}`);
  }
  const next = lines.slice(at + 1).find((l) => l.trim() !== '');
  if (next !== undefined && /^\s/.test(next)) {
    throw new Error(`multi-line value for frontmatter key: ${key}`);
  }
  const quoted = raw.match(/^(["'])(.*)\1$/);
  if (!quoted && (/^["'#]/.test(raw) || /\s#/.test(raw))) {
    throw new Error(`unsupported value for frontmatter key: ${key}`);
  }
  const value = (quoted ? quoted[2] : raw).trim();
  if (value === '' || (!quoted && /^(null|~)$/i.test(value))) {
    throw new Error(`empty frontmatter key: ${key}`);
  }
  return value;
}

function main() {
  if (!existsSync(SKILLS_DIR)) {
    console.error(
      `gen-agent-skills: skills dir not found: ${SKILLS_DIR}\n` +
        'Clone PollyGlot/google-play-cli-skills next to this repo, or pass its ' +
        'skills/ path as the first argument (or via $GPLAY_SKILLS_DIR).',
    );
    process.exit(1);
  }

  const names = readdirSync(SKILLS_DIR, { withFileTypes: true })
    .filter((d) => d.isDirectory())
    .map((d) => d.name)
    .sort((a, b) =>
      a === FOUNDATION ? -1 : b === FOUNDATION ? 1 : a.localeCompare(b),
    );

  const skills = names.map((name) => {
    const file = join(SKILLS_DIR, name, 'SKILL.md');
    const content = readFileSync(file);
    const hex = createHash('sha256').update(content).digest('hex');
    let description;
    try {
      description = frontmatterField(content.toString('utf8'), 'description');
    } catch (err) {
      console.error(`gen-agent-skills: ${file}: ${err.message}`);
      process.exit(1);
    }
    return {
      name,
      type: 'skill-md',
      description,
      url: `${RAW_BASE}/${name}/SKILL.md`,
      digest: `sha256:${hex}`,
    };
  });

  const index = {
    $schema: 'https://schemas.agentskills.io/discovery/0.2.0/schema.json',
    skills,
  };

  mkdirSync(dirname(OUT), { recursive: true });
  writeFileSync(OUT, JSON.stringify(index, null, 2) + '\n');
  console.log(
    `gen-agent-skills: wrote ${skills.length} skills to ${OUT} (from ${SKILLS_DIR})`,
  );
}

main();
