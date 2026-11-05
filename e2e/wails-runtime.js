// Substitui o /wails/runtime.js nos testes: um barramento de eventos em memória.
// O teste lê o que a UI emitiu em window.__wails.emitted e simula o Go com window.__wails.fire.
const handlers = {};
const emitted = [];

window.__wails = {
  emitted,
  fire(name, data) {
    for (const h of handlers[name] ?? []) h({ name, data });
  },
};

export const Events = {
  On(name, cb) {
    (handlers[name] ??= []).push(cb);

    return () => {};
  },
  Emit(name, data) {
    emitted.push({ name, data });
  },
};
