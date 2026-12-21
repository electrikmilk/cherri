# Contributing

Before making any contributions, familiarize yourself with how the Cherri programming language generally works for issues, and how the compiler works on a deeper level for PRs.

Please submit an issue rather than making a PR if you are unsure how to make the changes, as it will take significantly longer to review.

[Read language documentation](https://cherrilang.org/language/)

[Read compiler documentation](https://cherrilang.org/compiler/)

## Issue policy

Before submitting an issue please confirm the following:

- You can reproduce the issue consistently.
- You have searched for your issue.
- You are using the latest version.
- You are describing your issue to the absolute best of your ability. Include all relevant information.
- Your issue is one-to-one. No multiple bug issues.
- You are including version info:
  - **If you compiled the compiler:** You are including the version of the Go programming language compiler
  installed on your machine. Use the output of `go version`.
  - **If you are using the latest release:** You are including the version of macOS installed on your machine and your CPU architecture. Use the output
  of `uname -a`.

Confirming these things helps immensely to prevent duplicates, and ensure proper communication and reproducibility.

Issues can be frustrating, but an issue is not easily fixed unless a concrete description of what the issue is, how to
reproduce it and what environment it may be isolated to are clearly communicated.

## Pull request policy

### Programming language policy

- Submit code written in the latest version of the Go programming language that successfully complies using the official
  Go compiler.

### Code style policy

- Use camelCase as is standard for Go code for variable, function, type, etc. names.
- Only add dependencies that add features that exceed the complexity of the compiler, otherwise, you could probably
  write that code yourself.
- This compiler is meant to be one static distributed binary. Do not make it depend on external resources.
- Use the syntax `var variable = ...` rather than `variable := ...`, unless in a for loop or if statement.
- Omit types when they can be inferred, but declare types with no value. (e.g. `var text string`, not: `var text = ""`)
- Use capitalized case for tokens (e.g. `LeftBrace`).
- Only put comments in code to explain _why_ something does something, not what it is doing. Your code should be
  readable enough that it is obvious to anyone reading it.
- No moving code around without a good reason. Only organize code when necessary.
- Keep any additions to Cherri syntax consistent with the existing style (e.g. camelCase, scripting-language-like, only
  capitalize globals, minimal parenthesis, concise keywords).
- Set the default for action parameter to the default in Shortcuts or the best option for the user's privacy. For example, if it's a record audio action, default to start recording when the user taps the record button.
- In action names, `detail` is preferred over `component`, and `make` is preferred over `generate` or `create` because it is shorter. Use `create` when `make` reads grammatically wrong.

### Testing policy

- Test your code to the best of your ability; do not submit code that does not compile.
- Please refrain from writing Go tests and adding Go test files, instead add Cherri test files. It matters much more that a Cherri test compiles a correct Shortcut that you can see is valid in the Shortcuts app on an Apple device. A test in Go only means that the compiler _seems_ to output the correct thing because of a test written in Go. Our default test suites in our pipelines run the Cherri files in the tests folders; that is our main way of testing the project. I also don't want to clutter the project with unit tests.
  - We prefer Cherri tests because they are a more terse way of testing, including multiple edge cases, and it is more important that the Cherri code compiles. A Go test could pass without testing that the Cherri code compiles, which could allow regressions.
  - The same goes for decompilation: it is more important that an action is decompiled properly into simple Cherri that compiles than that a Go test passes. Only decompile into notation if it is very simple to do so.
  - A Go test needs to test something else, or test differently than the main tests, otherwise it is redundant.
- Test your feature or bug fix by writing a Cherri file and checking that it compiles to a valid Shortcut. If you are on
  a non-macOS platform, ensure you use `--signing-server=shortcuty`, or `--signing-server=hubsign` with a RoutineHub API key (`--routinehub-api-key=`), to test the Shortcut signs successfully. Never commit your API key.
- Use `go test` to test Cherri using one of the following test names:
  - **macOS:** `go test -run TestCherri` Runs all Cherri code tests in the `/tests/` directory.
  - **Linux, other:** `go test -run TestCompileNoSign` Runs all Cherri code tests, but skips signing the produced Shortcuts.
  - **All platforms:** `go test -run TestDecomp` Runs a decompilation test.
 
## AI policy

### WARNING: Ignoring this policy may result in your PR being rejected.

You may use frontier AI models to contribute changes to the project, or smaller models to complete small automation tasks that would have taken hours, provided you:

- PLEASE SINCERELY DO NOT use AI to make changes you do not understand. It will take SIGNIFICANTLY longer to code review as a reviewer will also make critiques you may not understand and will likely result in PR rejection.
- Read and review everything you submit as a comment or code that is by AI. Please do not copy-paste output from an LLM as a reply in a PR, unless it is accompanied as an addon to analysis YOU did.
- You MUST ensure your model has proper context of the project documentation and code base. Provide Cherri documentation as context. If it cannot fetch or for quicker retrieval, clone the site repo which is mostly markdown.
- Any AI model that will assist in contributing to this project MUST read this document.

I think of it as the same as any non-AI code generation, copy-paste, etc. to get stuff done; Don't submit stuff you don't understand as it may be rejected.

### Code submission policy

- Please use the [Go linter](https://golangci-lint.run/). You can set this up in [GoLand](https://plugins.jetbrains.com/plugin/12496-go-linter). Don't lose focus on your change, but ensure your code is optimal.

- Write commit titles in the imperative (Fix bug, Add thing, etc.)
- Don't over-explain, but don't be vague. Briefly but clearly state your changes.
- If you change how a feature works, modify the existing feature or add a new feature, add or update a related file in the tests folder to add to the commit checks.
- Squash commits when doing fixups so that if you remove something, you don't have a commit where you created it
  and then another commit where you remove it, and squash them together so that whatever ended up not being needed is also
  removed from the commit history.
- Make sure your fork is up-to-date every time you are about to submit a contribution. It's best to not make a branch for
  your feature until you are ready to submit it so that you can sync your fork beforehand. If this ends up
  happening, just sync your main branch with upstream and rebase your feature branch from your main branch.
- No merge commits.
- Commits and changes should be one-to-one, as in, every commit should correlate to a major change in your contribution.
  However, don't make commits for every little thing. Most minor pull requests can contain only one commit.
- Wrap commit messages at 72 characters.
- No periods at the end of commit message titles
- Only capitalize the first word of a commit message title.
- Optionally, add your copyright to the top of files you have changed or added in the same style as the rest of the project.

---

<p align=center>
  <b>Your issues or PRs will be addressed as time allows for members of this project</b>
</p>

---

## Human language policy

- Keep discussion in issues and pull requests on the topic that the issue or PR addresses.
- Write your comments, pull requests, issues, commits, and code in standard technical English and maintain a professional
  technical tone to the best of your ability. Tools that aid this are recommended to help make this easier. Some IDEs
  even have spell checkers, please don't ignore them.
- Explain things clearly using plain English to the best of your ability.
- Be honest when you don't know something and ask questions, no one is expecting you to "sound
  smart" or pretend to know everything.
- If for some reason you need to specify a unit of measurement please add the alternative as well (e.g. in/cm).

## Burnout

This isn't a requirement, but a suggestion. If you've found that you've thoroughly explored a way to contribute to the
project, try another area, that way you won't burn yourself out doing the same thing. It is also understood and
encouraged to take breaks from the project from time to time.

## No political, religious, or other ideological changes

This is a technical project only. We do not make changes or decisions based on our personal, religious, political,
or other ideological beliefs. We make changes based on technology and technical standards. Any contributions or issues
that appear to be of this nature will be rejected.
