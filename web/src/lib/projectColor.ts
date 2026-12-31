// Matizes espaçados, sem o âmbar e o vermelho, que têm significado próprio na interface.
const HUES = [255, 300, 340, 165, 200, 130, 280, 225];

/** Cor estável por projeto, para reconhecê-lo no quadro geral. */
export const projectColor = (id: number) => `oklch(var(--project-l) 0.13 ${HUES[id % HUES.length]})`;
