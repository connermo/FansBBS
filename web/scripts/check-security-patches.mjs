// Regression for GHSA-gcqx-w48m-w2h4: both target and source may carry
// an own __proto__ property, including objects without Object.prototype.
import assert from 'node:assert/strict'
import { createRequire } from 'node:module'
const require = createRequire(import.meta.resolve('@sveltejs/vite-plugin-svelte'))
const merge = require('deepmerge')
const poison = JSON.parse('{"__proto__":{"elevated":true},"safe":1}')
for (const [target, source] of [[poison, {}], [Object.create(null), poison], [{}, poison]]) {
  const result = merge(target, source)
  assert.equal(Object.getPrototypeOf(result), Object.prototype)
  assert.equal(result.elevated, undefined)
  assert.equal(Object.hasOwn(result, '__proto__'), false)
  assert.equal(result.safe, 1)
}
assert.deepEqual(merge({ nested: { a: 1 } }, { nested: { b: 2 } }), { nested: { a: 1, b: 2 } })
console.log('deepmerge prototype-poisoning regressions passed')
