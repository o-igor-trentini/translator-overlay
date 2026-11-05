export const $ = id => document.getElementById(id);
export const el = (tag, cls, text) => Object.assign(document.createElement(tag), { className: cls || '', textContent: text || '' });

export const listOf = lis => {
  const ul = el('ul', 'list');

  ul.append(...lis);

  return ul;
};
