import { ref, watchEffect } from "vue";

export type Theme = "dark" | "light";
const KEY = "batuta-theme";

function stored(): Theme {
  try {
    return localStorage.getItem(KEY) === "light" ? "light" : "dark";
  } catch {
    return "dark"; // armazenamento bloqueado pelo navegador
  }
}

/** Escuro é o padrão; a escolha fica neste navegador. */
export const theme = ref<Theme>(stored());

export function toggleTheme() {
  theme.value = theme.value === "dark" ? "light" : "dark";
  try {
    localStorage.setItem(KEY, theme.value);
  } catch {
    // vale só até recarregar
  }
}

watchEffect(() => {
  document.documentElement.dataset.theme = theme.value;
});
