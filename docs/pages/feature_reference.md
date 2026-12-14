---
layout: doc
title: Luaf Feature Reference
tags: luaf
---

Luaf tries to support as much as possible of PUC lua plus more on top. It also 
adds some additions to it that were recently added to luaJIT as well such as 
compound assignments, shorthand function definition, nil coalescing and more!

## Unsupported Features
- Garbage collector settings. For now luaf does not use its own gc but rather lazily depends on the host language.
- Userdata is largely available to enable better embedded application dev but 
  this version of lua does not have that focus 
- debug library. Most of the debug library is unsupported largely because I think 
  it shouldn't generally be used by most outside of the lua development team. 
  - Hooks slow down your application and complicate the runtime, you probably don't need them.
  - Get/Set upvalues/locals. You should not be subverting the runtime for your application.
  - Get/Set Userdata see above
  - Registry same as userdata.

## Additional Features
- Simple config usage `err := luaf.Confg(filepath, &cfg)` to use this library as complicated config tool.
- `io.readline()`: read input from user using standard readline.
- `io.stat(filepath)`: get file information. 
- `io.dir(dirpath)`: list directory entries, can be used like `for i, path in ipairs(io.dir("~/.config")) do end`
- `io.touch(filepath [, atime [, mtime]])`: touch a file, either creating it our updating its time.
- `io.walk(path, fn)`: walk a directory recursively and call the function for each.
- `os.chdir(path)`: change the current working directory. 
- `os.currentdir()`: get the current working directory. 
- `os.link(old, new[, symlink])`: create a symlink for a file.
- `os.mkdir(dirname)`: create directory.
- `os.rmdir (dirname)`: delete directory.
- Builtin extra libraries
    - `require("class")`: built in class library.
    - `require("tmpl")`: built in templating library.
    - `require("term")`: built in terminal tools like cli arg parsing and ansi codes.
    - `require("encoding")`: built in json and lua encodings for data storage.
- LuaJIT additions
  - `const` declaration `const MAX_ITEM = 100`
  - `continue` statement
  - Underscores in Number Literals example: `1_000_000`
  - Bitwise Operator `~>>`
  - Customary Operators: `!`, `&&`, `||`, `!=`
  - nil-Coalescing Operator `??` examples: `local a = options.greet ?? "Hello world!"`
  - Safe Navigation Operator `?.` examples: `a?.[key]` `a?.field` `a?.[key]` `obj?.:method(…)` `obj:method?.(…)`
  - Compound Assignment Operators: `+=`, `-=`, `*=`, `/=`, `%=`, `&=`, `|=`, `<<=`, `>>=`, `~>>=`, `..=`
  - Ternary ?: conditional operator `local a = ok ? "yes" : "no"`
  - Short Function Expression examples: `f = a -> a+1`  `f = |a| -> a+1` `f = |a| -> do return a+1 end`
    - Allows `a = -> print("hi")` assignment without any params or param bars
- Built in subcommands
    - `luaf test` will find paths that end with `_test.lua` and run them. Tests are written
      RSpec style with the globals `describe`, `it`, `setup`, `teardown`, `beforeEach`,
      `afterEach`, `pending` and `fail`, and `assert` is extended with matchers such as
      `assert.Eq` and `assert.Error`. Output is colored when stdout is a terminal, which can be
      disabled with `--no-color` or by setting `NO_COLOR`.
    - `luaf doc` will generate documentation based on doc tags in the source code.
    - others that are not yet complete such as `lint`, `fmt`, and `lsp`.
