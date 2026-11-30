---
name: typescript
version: "0.1"
status: provisional
description: "Baseline guidance for designing and building software in TypeScript: compiler settings, types at boundaries, modeling and narrowing, public types, erasable syntax, errors, and validation."
---

# TypeScript Manual

This is portable baseline guidance for designing and building software in TypeScript. It covers the type system and toolchain, sets no folder layout, and gives no framework guidance. See [Manuals](README.md) for adoption and the relationship to canonical requirements.

This manual builds on the [JavaScript manual](javascript.md), named `javascript` in the catalog. General modules, dependencies, errors, async behavior, configuration, external boundaries, and testing belong there and are not repeated here. Adopting `typescript` does not adopt `javascript`; a project that wants both adopts both explicitly.

The baseline assumes TypeScript 4.4 or later. A practice using a newer feature names its minimum version; selected earlier feature introductions are also named below. Choose compiler and runtime versions deliberately and check their official documentation. The TypeScript compiler (`tsc`), `tsconfig.json`, and platform-native APIs are named directly. Other tools are discussed by category; an example is not a mandatory default.

## Compiler settings

- Enable `strict` in `tsconfig.json` (TypeScript 2.3). Review new errors when upgrading: the checks included in `strict` can grow between compiler releases. See the [strict reference](https://www.typescriptlang.org/tsconfig/strict.html).
- Choose additional checks deliberately. For indexed access, `noUncheckedIndexedAccess` (TypeScript 4.1) adds `undefined` to unchecked reads, including array indexing; handle the absent case rather than asserting it away. See the [option reference](https://www.typescriptlang.org/tsconfig/noUncheckedIndexedAccess.html).
- When a bundler or runtime only strips types, run `tsc --noEmit` separately against the project's configuration. Successful transpilation is not a type check. Match module resolution and emitted JavaScript settings to the actual runtime or build tool; type checking should describe the program that runs. See [The Basics](https://www.typescriptlang.org/docs/handbook/2/basic-types.html).

## Types at boundaries

The JavaScript manual owns [external boundaries](javascript.md#external-boundaries). The additional TypeScript concern is that static types disappear at runtime:

- Receive an unvalidated value as `unknown`, and narrow it after checking its shape. An annotation or `as` assertion does not validate parsed JSON or a response. Keep assertions out of the path that establishes trust. See [Everyday Types](https://www.typescriptlang.org/docs/handbook/2/everyday-types.html).
- When validation needs a reusable schema, choose a runtime-validation library by the project's needs. Derive the TypeScript type from that schema when supported, or check that the schema and type agree. No particular library is the default.
- Treat a user-defined type predicate as code that can be wrong: its claimed type is a promise to the compiler, not proof that its implementation checks every field. Test malformed and missing values as well as valid ones.

## Modeling and narrowing

- Model mutually exclusive states or expected results as a discriminated union, with a literal tag for each case, instead of optional fields that permit impossible combinations. Narrow on that tag. When all cases should be covered, use `never` to make a newly added case visible to the compiler. See [Narrowing](https://www.typescriptlang.org/docs/handbook/2/narrowing.html).
- Prefer control-flow narrowing to assertions. Justify each `as` assertion and non-null assertion (`!`) locally with the invariant that makes it safe. Avoid double assertions through `unknown` that merely silence a mismatch.
- Use literal types for a closed vocabulary and `readonly` properties or arrays where callers should not mutate through that reference. These are compile-time constraints; `readonly` does not freeze an object or prevent changes through another alias. See [Object Types](https://www.typescriptlang.org/docs/handbook/2/objects.html).
- When suppressing an expected compiler error is necessary, use `@ts-expect-error` (TypeScript 3.9) with a local reason. It reports an unused directive when that line no longer produces an error; check that the error is the one intended. See the [3.9 release notes](https://www.typescriptlang.org/docs/handbook/release-notes/typescript-3-9.html).

## Public types

- Treat exported types as an API. Give public inputs and results small, deliberate names, and annotate exported function boundaries when inferred types would expose implementation details. Let local values infer their types where that keeps the code clear.
- Use `import type` and `export type` for type-only dependencies (TypeScript 3.8). They are erased; keep a value import when code needs a runtime value. See the [3.8 release notes](https://www.typescriptlang.org/docs/handbook/release-notes/typescript-3-8.html).
- When publishing declarations for other projects, check them with the oldest compiler version the package promises to support. A type that compiles in the authoring project can still use syntax a consumer's compiler cannot parse.

## Erasable syntax

- When executing TypeScript through type stripping, choose syntax that can disappear without generating JavaScript. Avoid enums, parameter properties, namespaces with runtime code, and import/export assignment syntax on that path. With TypeScript 5.8 or later, `erasableSyntaxOnly` diagnoses most such constructs; it does not establish complete runtime compatibility. See the [5.8 release notes](https://www.typescriptlang.org/docs/handbook/release-notes/typescript-5-8.html).
- When using Node.js's built-in stripping, distinguish its milestones: introduced experimentally in 22.6.0, enabled by default in 22.18.0 and 23.6.0, and stable in 24.12.0 and 25.2.0. Earlier releases that support it may need an experimental flag. It performs no type checking, ignores `tsconfig.json`, and does not support `.tsx` files. Keep `tsc` as a separate check and run the program on every supported runtime. See [Node.js TypeScript support](https://nodejs.org/api/typescript.html).

## Errors

The JavaScript manual owns [error handling](javascript.md#errors). The type-specific guidance is:

- Keep caught values as `unknown` and narrow them before reading properties, for example with `instanceof Error`. `useUnknownInCatchVariables` (TypeScript 4.4, included in `strict`) supplies this default; avoid opting back into `any`. See the [4.4 release notes](https://www.typescriptlang.org/docs/handbook/release-notes/typescript-4-4.html).
- When callers need to branch on an expected failure, represent it in a discriminated result union. A return type does not describe thrown exceptions or a promise's rejection type; handle unexpected failures at the existing error boundary.

## Testing and validation

The JavaScript manual owns the [general test practices](javascript.md#testing-and-validation). Add the checks static types need:

- Run type checking locally and in CI, independently of runtime tests and any transpilation-only build. Verify that the intended source and test files are part of the checked program; files outside that program receive no protection from the check.
- Test runtime validators and narrowing helpers with invalid shapes, absent fields, and boundary values. Passing a type check cannot establish that external data conforms to a type.
- When maintaining public declarations, add consumer type checks for the supported compiler range and representative inputs and results. When a test intentionally rejects an invalid call, keep its expected error specific enough to notice an unrelated failure.
