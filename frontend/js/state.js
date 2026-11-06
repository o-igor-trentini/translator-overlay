// Estado compartilhado entre os módulos. current é o id da busca em curso: respostas de buscas antigas são ignoradas.
export const state = {
  current: 0,
  lastWord: '',
  lastFresh: false, // a última busca pediu explicação nova (Regenerate)
  lang: 'pt',
  features: { dictionary: true, ai: true },
  recent: [],
  vocab: [], // palavras marcadas com ★, como o Go guardou
  // A busca só aparece quando tudo o que foi pedido chegou; até lá, o loading.
  pending: { dict: false, ai: false },
  dictData: null, // dict:result da busca atual
  explainText: '',
  explainEnd: null, // explain:end da busca atual
  canRegen: false, // a explicação atual terminou com texto
};
