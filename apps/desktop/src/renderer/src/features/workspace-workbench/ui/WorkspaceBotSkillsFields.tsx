import type { Dispatch, SetStateAction } from "react";
import type { BotDefinition, BotSaveInput } from "@tutti-os/client-tuttid-ts";
import { Button, Input } from "@tutti-os/ui-system";
import { useTranslation } from "@renderer/i18n";

const localSkillPrefix = "local-skills/";
const maxSkillBytes = 12_000;

export function botDraftSkillFiles(bot: BotDefinition) {
  const entries = (bot.importedSkills ?? [])
    .filter(({ id }) => id.startsWith(localSkillPrefix))
    .map(({ id, text }) => [id, text]);
  return entries.length ? Object.fromEntries(entries) : undefined;
}

export function WorkspaceBotSkillsFields({
  draft,
  bot,
  setDraft,
  run,
  disabled
}: {
  draft: BotSaveInput;
  bot?: BotDefinition;
  setDraft: Dispatch<SetStateAction<BotSaveInput>>;
  run: (task: () => Promise<void>) => Promise<void>;
  disabled: boolean;
}) {
  const { t } = useTranslation();
  const imported = draft.orcaFiles
    ? Object.entries(draft.orcaFiles)
        .filter(
          ([id, text]) => /^skills\/[^/]+\/SKILL\.md$/u.test(id) && text.trim()
        )
        .map(([id, text]) => ({ id, text, title: id.split("/")[1] }))
    : (bot?.importedSkills ?? []).filter(
        ({ id }) => !id.startsWith(localSkillPrefix)
      );
  const local = Object.entries(draft.skillFiles ?? {}).map(([id, text]) => ({
    id,
    text,
    title: id.slice(localSkillPrefix.length, -3)
  }));

  function toggle(id: string, enabled: boolean) {
    setDraft((current) => {
      const approved = new Set(current.approvedSkills);
      if (enabled) approved.add(id);
      else approved.delete(id);
      return { ...current, approvedSkills: Array.from(approved) };
    });
  }

  function remove(id: string) {
    setDraft((current) => {
      const files = { ...current.skillFiles };
      delete files[id];
      return {
        ...current,
        skillFiles: files,
        approvedSkills: current.approvedSkills?.filter((item) => item !== id)
      };
    });
  }

  async function add(files: File[]) {
    if (
      files.some(
        (file) =>
          file.size > maxSkillBytes || !/^[^/\\\\:\r\n]+\.md$/iu.test(file.name)
      )
    ) {
      throw new Error("bot_skill_file_invalid");
    }
    const entries = await Promise.all(
      files.map(
        async (file) =>
          [file.name.slice(0, -3), (await file.text()).trim()] as const
      )
    );
    if (entries.some(([, text]) => !text))
      throw new Error("bot_skill_file_invalid");
    setDraft((current) => {
      const skillFiles = { ...current.skillFiles };
      for (const [name, text] of entries) {
        let id = localSkillPrefix + name + ".md";
        let copy = 2;
        while (Object.hasOwn(skillFiles, id) && skillFiles[id] !== text) {
          id = localSkillPrefix + name + " (" + copy + ").md";
          copy += 1;
        }
        skillFiles[id] = text;
      }
      return { ...current, skillFiles };
    });
  }

  return (
    <fieldset disabled={disabled} className="space-y-2 rounded-md border p-2">
      <legend>{t("bots.skills")}</legend>
      <p className="text-sm text-muted-foreground">{t("bots.skillScope")}</p>
      <label className="block text-sm">
        {t("bots.addSkill")}
        <Input
          type="file"
          multiple
          accept=".md"
          onChange={(event) => {
            const files = Array.from(event.currentTarget.files ?? []);
            event.currentTarget.value = "";
            if (files.length) void run(() => add(files));
          }}
        />
      </label>
      {[...imported, ...local].map(({ id, title, text }) => (
        <div key={id} className="space-y-1">
          <div className="flex items-center justify-between gap-2">
            <label className="flex items-center gap-2 text-sm">
              <input
                type="checkbox"
                checked={draft.approvedSkills?.includes(id) ?? false}
                onChange={(event) => toggle(id, event.target.checked)}
              />
              {title}
            </label>
            {id.startsWith(localSkillPrefix) ? (
              <Button
                type="button"
                variant="ghost"
                size="sm"
                onClick={() => remove(id)}
              >
                {t("bots.removeSkill")}
              </Button>
            ) : null}
          </div>
          <details className="text-sm">
            <summary>{t("bots.skillPreview")}</summary>
            <pre className="max-h-60 whitespace-pre-wrap overflow-y-auto break-words">
              {text}
            </pre>
          </details>
        </div>
      ))}
    </fieldset>
  );
}
