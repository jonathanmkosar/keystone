// The calls of the Skills page (P26). The routes are
// in docs/architecture/skills.md and hooks.md, and their shapes in
// docs/api/openapi.json.

import { ApiError, call } from "./api";

export type Skill = {
  id: string;
  name: string;
  /** What work it is for, in a line. Every call carries it. */
  when: string;
  /** How the work is done. Sent once the agent has loaded the skill. */
  instructions: string;
  on: boolean;
  /** The registry name of the model its work is done on. Absent is the chat's own. */
  model?: string;
  made_by: "person" | "agent";
  loads: number;
  last_loaded?: string;
  /** How many earlier versions are kept. */
  before: number;
};

export type SkillLimits = { most: number; name_max_chars: number; when_max_chars: number; instructions_max_chars: number };
/** A skill written from a job the person asked for more than once. It waits for their yes. */
export type SkillOffer = {
  id: string;
  name: string;
  when: string;
  instructions: string;
  /** The times it was asked for, newest first, in the person's words. */
  asked: { chat_id: string; turn_id: string; said: string; at: string }[];
};
export type SkillList = { skills: Skill[]; /** Absent on an older server. */ offers?: SkillOffer[]; limits: SkillLimits };
export type SkillChange = { name?: string; when?: string; instructions?: string; markdown?: string; on?: boolean; model?: string };

export type Hook = {
  id: string;
  name: string;
  moment: "before" | "after";
  tool: string;
  words: string[];
  from?: string;
  to?: string;
  does: "stop" | "note";
  say?: string;
  on: boolean;
  made_by: "person" | "agent";
  runs: number;
  last?: { did: string; tool: string; chat_id: string; at: string };
  /** What it does, in a sentence. */
  says: string;
};

export type HookList = { hooks: Hook[]; limits: { most: number; say_max_chars: number } };
export type HookChange = Partial<Pick<Hook, "name" | "moment" | "tool" | "words" | "from" | "to" | "does" | "say" | "on">>;

const skillsPath = "/api/v1/skills";
const offersPath = "/api/v1/skill-offers";
const hooksPath = "/api/v1/hooks";
const one = (path: string, id: string) => `${path}/${encodeURIComponent(id)}`;

function isRow(v: unknown): boolean {
  const r = v as Record<string, unknown> | null;
  return typeof r === "object" && r !== null && typeof r.id === "string" && typeof r.name === "string" && typeof r.on === "boolean";
}

function row<T>(data: unknown): T {
  if (!isRow(data)) throw new ApiError("not-ready", 200);
  return data as T;
}

export async function listSkills(): Promise<SkillList> {
  const data = (await call("GET", skillsPath)) as Partial<SkillList> | undefined;
  if (!Array.isArray(data?.skills) || !data.skills.every(isRow) || !data.limits) throw new ApiError("not-ready", 200);
  return data as SkillList;
}

/** Keeps an offered skill, with the words the person changed. */
export const saveOffer = async (id: string, s: SkillChange) => row<Skill>(await call("POST", `${one(offersPath, id)}/save`, s));
export const declineOffer = async (id: string) => void (await call("POST", `${one(offersPath, id)}/decline`));

export const addSkill = async (s: SkillChange) => row<Skill>(await call("POST", skillsPath, s));
export const changeSkill = async (id: string, s: SkillChange) => row<Skill>(await call("PATCH", one(skillsPath, id), s));
/** Puts back the words a skill had before its last change. */
export const skillBack = async (id: string) => row<Skill>(await call("POST", `${one(skillsPath, id)}/back`));
export const removeSkill = async (id: string) => void (await call("DELETE", one(skillsPath, id)));

export async function listHooks(): Promise<HookList> {
  const data = (await call("GET", hooksPath)) as Partial<HookList> | undefined;
  if (!Array.isArray(data?.hooks) || !data.hooks.every(isRow) || !data.limits) throw new ApiError("not-ready", 200);
  return data as HookList;
}

export const addHook = async (h: HookChange) => row<Hook>(await call("POST", hooksPath, h));
export const changeHook = async (id: string, h: HookChange) => row<Hook>(await call("PATCH", one(hooksPath, id), h));
export const removeHook = async (id: string) => void (await call("DELETE", one(hooksPath, id)));
