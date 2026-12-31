import { computed } from "vue";
import { useProjects, useRunners } from "./queries";

/** Projeto, runner e o que impede um agente de trabalhar nele agora. */
export function useProjectRunner(projectId: () => number) {
  const { data: projects } = useProjects();
  const { data: runners } = useRunners();
  const project = computed(() => projects.value?.find((p) => p.id === projectId()));
  const runner = computed(() => runners.value?.find((r) => r.id === project.value?.runnerId));
  const profiles = computed(() => runner.value?.profiles ?? []);
  const blocked = computed(() => {
    if (!project.value || !runners.value) return "";
    if (!project.value.repoPath || !runner.value)
      return "Defina o runner e o repositório deste projeto em Projetos para trabalhar com agentes.";
    return runner.value.online ? "" : `O runner “${runner.value.name}” está desconectado.`;
  });
  return { project, profiles, blocked };
}
