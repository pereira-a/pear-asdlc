# Changelog

## [2.0.0](https://github.com/pereira-a/pear-asdlc/compare/v1.2.0...v2.0.0) (2026-12-30)


### ⚠ BREAKING CHANGES

* pear-ingest needs a task ID with a spec, and pear-plan no longer records an approval from the chat.

### Features

* **cli:** add pear show command and open artifacts at gates ([08ce0b1](https://github.com/pereira-a/pear-asdlc/commit/08ce0b1a4562df3eae08b41c73f3087e694724ee))
* **cli:** add the pear run command ([ae8f8cf](https://github.com/pereira-a/pear-asdlc/commit/ae8f8cfcf301b38e37bb656250e759bc4b2ff0cd))
* **cli:** add the prepared pull request contract ([86aa71d](https://github.com/pereira-a/pear-asdlc/commit/86aa71d057cd6e23bb9e8d4561b7f8a076b53177))
* **cli:** ignore spec metadata and report changed specs in pear ([8fe6a5b](https://github.com/pereira-a/pear-asdlc/commit/8fe6a5ba131ffe601a8c8a4b642b3ff8ea2de95b))
* **cli:** open artifacts at gates and document pear show ([5a2681d](https://github.com/pereira-a/pear-asdlc/commit/5a2681df8c4d6f6a88c44ba2bacdddd0f1e13b33))
* **cli:** run the PR phase headless with an approval gate ([4486ec5](https://github.com/pereira-a/pear-asdlc/commit/4486ec5ea8d68840d0cc9722c505e04d068e5a25))
* **cli:** show readable gate views in pear run ([49f579f](https://github.com/pereira-a/pear-asdlc/commit/49f579f3fefe9795c94d88770e0329af7268dda4))
* **cli:** show the running phase in pear run ([0296057](https://github.com/pereira-a/pear-asdlc/commit/0296057c86027d5a734b18c18661b7311c4fe7d6))
* **cli:** stack fields of open decisions ([c17e155](https://github.com/pereira-a/pear-asdlc/commit/c17e155eb0bf9f07b639fbd9240a969e0fcc4a2e))
* **cli:** take phase feedback in pear and continue pi sessions ([1b8c32e](https://github.com/pereira-a/pear-asdlc/commit/1b8c32e1286e37a9d3df1c357c14c7b1793e7a53))
* **cli:** tell when the spec changed before a phase ([6ceb01d](https://github.com/pereira-a/pear-asdlc/commit/6ceb01d78da8686b6bd2ec1c19e44d6d8d00af68))
* **cli:** use the feedback keys in the prompt ([51fdc50](https://github.com/pereira-a/pear-asdlc/commit/51fdc50eb8561c9c51b30e3ff83680d8805b0be1))


### Bug Fixes

* **cli:** show the columns of a table without rows ([3a4d641](https://github.com/pereira-a/pear-asdlc/commit/3a4d641d186daf9b0643fc5eb0aa2cfd8ecf4e13))


### Documentation

* describe pear and release it with its own version ([22f0c2e](https://github.com/pereira-a/pear-asdlc/commit/22f0c2ea5f1936a3c0eb68cb92f868b319544171))

## [1.2.0](https://github.com/pereira-a/pear-asdlc/compare/v1.1.0...v1.2.0) (2026-12-26)


### Features

* **skills:** support reruns ([9127da2](https://github.com/pereira-a/pear-asdlc/commit/9127da2b250a1be6a97c9b18d63e9149881800e5))

## [1.1.0](https://github.com/pereira-a/pear-asdlc/compare/v1.0.1...v1.1.0) (2026-12-22)


### Features

* **implement:** force the follow of commit conventions from AGENTS.md ([cf332b7](https://github.com/pereira-a/pear-asdlc/commit/cf332b77ebbfd806db9011350acf117abb637ed5))
* **plan:** add web search capabilities ([c2a1e3d](https://github.com/pereira-a/pear-asdlc/commit/c2a1e3d79a65dec39947c12924bd825d2b8d0712))

## [1.0.1](https://github.com/pereira-a/pear-asdlc/compare/v1.0.0...v1.0.1) (2026-12-19)


### Bug Fixes

* add guardrail to MADR reading to avoid context poisoning with alternative decisions ([6a2b60a](https://github.com/pereira-a/pear-asdlc/commit/6a2b60a89903e83d585ea74c19a8537bbf2e859c))

## 1.0.0 (2026-12-19)


### Features

* add versioning to artifacts ([74fa123](https://github.com/pereira-a/pear-asdlc/commit/74fa1230d3dd3ec87bb3847c6dfbb162569e8d3f))
* AGENTS.md template ([fb8efc1](https://github.com/pereira-a/pear-asdlc/commit/fb8efc101cbafb2b02de3a5aff19a08790328f76))
* pear-implement skill ([d126c02](https://github.com/pereira-a/pear-asdlc/commit/d126c02f723a73aa246cd9badef7898af153d54b))
* pear-ingest skill ([fab1bed](https://github.com/pereira-a/pear-asdlc/commit/fab1bedb6b1fe8d4da56de01b70e34dae89a3f9c))
* pear-plan improvements ([413a687](https://github.com/pereira-a/pear-asdlc/commit/413a687f06efcd6607daf8064a51a71fb5caef65))
* pear-plan skill ([2bc2bf4](https://github.com/pereira-a/pear-asdlc/commit/2bc2bf483c1dfbd1d84a4a743a0c75dd1f4de8eb))
* pear-pr skill ([d8e5b8f](https://github.com/pereira-a/pear-asdlc/commit/d8e5b8f9de69b3d17df5891a27ce692e7e1fcfec))
* pear-research skill ([6957afa](https://github.com/pereira-a/pear-asdlc/commit/6957afa611aa00227a2295c70d0e48c9332a6555))
* pear-verify skill ([48894be](https://github.com/pereira-a/pear-asdlc/commit/48894bee8c4f0dccfb48754b7dab25efc4f35530))
* remove contract version ([147a473](https://github.com/pereira-a/pear-asdlc/commit/147a473253f332adc2b46d23827dea4f0b996053))
* rule for destructive command in implement skill ([f53b3de](https://github.com/pereira-a/pear-asdlc/commit/f53b3de57047e0d92a291e88e86b55859e2e6aba))


### Miscellaneous Chores

* release 1.0.0 ([3d31f0b](https://github.com/pereira-a/pear-asdlc/commit/3d31f0baa753aca0dff93f68a60bc0e8d62286c0))
