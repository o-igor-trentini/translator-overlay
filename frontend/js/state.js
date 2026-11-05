// Estado compartilhado entre os módulos. current é o id da busca em curso: respostas de buscas antigas são ignoradas.
export const state = {
  current: 0,
  lastWord: "",
  lang: "pt",
  features: { dictionary: true, ai: true },
  recent: [],
  explainText: "",
  explainDone: false,
  canRegen: false, // a explicação atual terminou com texto
};
