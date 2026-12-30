# Changelog

## 1.0.0 (2026-12-30)


### ⚠ BREAKING CHANGES

* **cli:** pear run no longer accepts the --from option; use pear feedback instead.

### Features

* **artifact:** read commits and write the plan review ([3e19e37](https://github.com/pereira-a/pear-asdlc/commit/3e19e37f435acec2894a7f04f3048931dad050c2))
* **artifact:** simplify enum function ([dae7ec5](https://github.com/pereira-a/pear-asdlc/commit/dae7ec512c6b0bed9fb06012a45ff7b5154025cc))
* **cli:** add feedback, the final review and the run flags ([d04df30](https://github.com/pereira-a/pear-asdlc/commit/d04df3006956d6f76529431affeca5c734ca47b4))
* **cli:** add pear show command and open artifacts at gates ([08ce0b1](https://github.com/pereira-a/pear-asdlc/commit/08ce0b1a4562df3eae08b41c73f3087e694724ee))
* **cli:** add pear status command ([a58cb5f](https://github.com/pereira-a/pear-asdlc/commit/a58cb5f4e0f72e62cefc07af77406b4ed0e08e7c))
* **cli:** add the pear feedback command ([2045dd1](https://github.com/pereira-a/pear-asdlc/commit/2045dd1fd7bf0dcbc3bab3e8c87f8a61e5138dbc))
* **cli:** add the pear run command ([ae8f8cf](https://github.com/pereira-a/pear-asdlc/commit/ae8f8cfcf301b38e37bb656250e759bc4b2ff0cd))
* **cli:** add the pear show command ([ab4185a](https://github.com/pereira-a/pear-asdlc/commit/ab4185a53347456fd61dc5c52d40a23e31290ec1))
* **cli:** add the prepared pull request contract ([86aa71d](https://github.com/pereira-a/pear-asdlc/commit/86aa71d057cd6e23bb9e8d4561b7f8a076b53177))
* **cli:** add the pull request states and gates ([2f11748](https://github.com/pereira-a/pear-asdlc/commit/2f11748cfe7e3d1637c192988b997b3dddfd18fa))
* **cli:** add the status command ([b13d591](https://github.com/pereira-a/pear-asdlc/commit/b13d591f4b43f781117f0a904fbe7d2b7e0c92d0))
* **cli:** build phase views for pear show ([5cbde2a](https://github.com/pereira-a/pear-asdlc/commit/5cbde2ac452b4197d922df5a33cd67fcb23c7b2c))
* **cli:** choose what each gate shows ([31e519d](https://github.com/pereira-a/pear-asdlc/commit/31e519d3de88e436d09feb3ff8322de57b8ba9cc))
* **cli:** compare the spec in pear status ([de57aa5](https://github.com/pereira-a/pear-asdlc/commit/de57aa5f0e3be9079c644ebbe6a270eb719de00e))
* **cli:** continue pi sessions and find session ids ([d0778d7](https://github.com/pereira-a/pear-asdlc/commit/d0778d703760222d854c6bc9ba2eba20908b3ab2))
* **cli:** decide the next pipeline action ([de7c16f](https://github.com/pereira-a/pear-asdlc/commit/de7c16f883b55b776bda6e8fab12c347026b3525))
* **cli:** draw gate views in terminal and plain mode ([15eabe0](https://github.com/pereira-a/pear-asdlc/commit/15eabe02b30b2c8abbd79433845bb3826a768843))
* **cli:** draw show title and frontmatter fields ([b090545](https://github.com/pereira-a/pear-asdlc/commit/b090545417c0dcd7225935bff38701f29b9daf7c))
* **cli:** expose phase reasons and document fields ([8b2759e](https://github.com/pereira-a/pear-asdlc/commit/8b2759e7ed14f393c62be51acb019345f462e21d))
* **cli:** ignore spec metadata and report changed specs in pear ([8fe6a5b](https://github.com/pereira-a/pear-asdlc/commit/8fe6a5ba131ffe601a8c8a4b642b3ff8ea2de95b))
* **cli:** ignore spec metadata in the comparison ([bd2cd9b](https://github.com/pereira-a/pear-asdlc/commit/bd2cd9b11375f4f4a0670a4a4d447ac4ec2178ea))
* **cli:** limit feedback to verify to the findings ([0a39926](https://github.com/pereira-a/pear-asdlc/commit/0a399269397233c3d3947f36d3aa477d35870735))
* **cli:** list task commits and read pear.yaml ([7181591](https://github.com/pereira-a/pear-asdlc/commit/71815915e27e24641b42a7bda392e2f6f86beb69))
* **cli:** open artifacts at gates and document pear show ([5a2681d](https://github.com/pereira-a/pear-asdlc/commit/5a2681df8c4d6f6a88c44ba2bacdddd0f1e13b33))
* **cli:** open the artifact in the editor ([83d5c5b](https://github.com/pereira-a/pear-asdlc/commit/83d5c5b0f7d3c72aeaadc31d1eb2079236dc8845))
* **cli:** read and validate task artifacts ([f60181f](https://github.com/pereira-a/pear-asdlc/commit/f60181f989c190998a1e52a7d866ac1523e6f217))
* **cli:** read artifact sections as items ([8fd4176](https://github.com/pereira-a/pear-asdlc/commit/8fd4176178a4cb6c99bea152eef3839635492f59))
* **cli:** read feedback text with Bubble Tea ([34b82bd](https://github.com/pereira-a/pear-asdlc/commit/34b82bd74ce88d64db05c2cf21108edeef47f343))
* **cli:** read markdown blocks and inline text ([79d3b37](https://github.com/pereira-a/pear-asdlc/commit/79d3b37a7c68973c5ae2c72dbf8222417511ff63))
* **cli:** read the tip commit of a branch ([7679252](https://github.com/pereira-a/pear-asdlc/commit/7679252d74d1791e306e42d50b871dc4cf4167bf))
* **cli:** reject plan approval written by an agent ([94a3f52](https://github.com/pereira-a/pear-asdlc/commit/94a3f52ccdb818b23796c22d0d608152ad680fde))
* **cli:** remove the --from option of pear run ([e1a12e7](https://github.com/pereira-a/pear-asdlc/commit/e1a12e78b1de9345215bcf6a6b1f5e0d94bc8e28))
* **cli:** report pi activity from the event stream ([66d596a](https://github.com/pereira-a/pear-asdlc/commit/66d596ace3ea35c61bcce7548488549c3d4a3a9c))
* **cli:** run phases through the ui printer ([ae265fb](https://github.com/pereira-a/pear-asdlc/commit/ae265fbf0c9cc0f4010bf18bfec6bf4c21f63836))
* **cli:** run the headless pull request phase and approval ([b46b3a0](https://github.com/pereira-a/pear-asdlc/commit/b46b3a09b35343d4258560f7f4f930cbd9eaf5b0))
* **cli:** run the phases with headless pi sessions ([73efef1](https://github.com/pereira-a/pear-asdlc/commit/73efef1a03abd77736a17e136c46ae15c31f7d67))
* **cli:** run the PR phase headless with an approval gate ([4486ec5](https://github.com/pereira-a/pear-asdlc/commit/4486ec5ea8d68840d0cc9722c505e04d068e5a25))
* **cli:** show a live area for a running phase ([95c9a01](https://github.com/pereira-a/pear-asdlc/commit/95c9a0102db17e3667e0f52133b3ee118f2744bc))
* **cli:** show gate views in pear run ([0ebfba4](https://github.com/pereira-a/pear-asdlc/commit/0ebfba424aa4fb8534a04e14975e75b337689968))
* **cli:** show readable gate views in pear run ([49f579f](https://github.com/pereira-a/pear-asdlc/commit/49f579f3fefe9795c94d88770e0329af7268dda4))
* **cli:** show the prepared pull request at the PR gates ([6cd920f](https://github.com/pereira-a/pear-asdlc/commit/6cd920fd0cff84ee0b60bee75621646b9b968d7f))
* **cli:** show the running phase in pear run ([0296057](https://github.com/pereira-a/pear-asdlc/commit/0296057c86027d5a734b18c18661b7311c4fe7d6))
* **cli:** stack fields of open decisions ([c17e155](https://github.com/pereira-a/pear-asdlc/commit/c17e155eb0bf9f07b639fbd9240a969e0fcc4a2e))
* **cli:** style gate titles, IDs and field labels ([5ebcd55](https://github.com/pereira-a/pear-asdlc/commit/5ebcd55a8e4664505b6b56c47da56d0ebc6b54f7))
* **cli:** take and deliver phase feedback in pear ([c801de0](https://github.com/pereira-a/pear-asdlc/commit/c801de01dde7fc51040208484d3731a713ef999b))
* **cli:** take phase feedback in pear and continue pi sessions ([1b8c32e](https://github.com/pereira-a/pear-asdlc/commit/1b8c32e1286e37a9d3df1c357c14c7b1793e7a53))
* **cli:** tell when the spec changed before a phase ([6ceb01d](https://github.com/pereira-a/pear-asdlc/commit/6ceb01d78da8686b6bd2ec1c19e44d6d8d00af68))
* **cli:** use the feedback keys in the prompt ([51fdc50](https://github.com/pereira-a/pear-asdlc/commit/51fdc50eb8561c9c51b30e3ff83680d8805b0be1))
* **pipeline:** add gate kinds, choices and the changed spec row ([204631a](https://github.com/pereira-a/pear-asdlc/commit/204631a97df96374e9886ac6d1697f3157ff22d6))
* **pi:** run pi sessions and read the event stream ([1a2f9e7](https://github.com/pereira-a/pear-asdlc/commit/1a2f9e795802359915fbce715a316ff039182842))


### Bug Fixes

* **cli:** check the write errors of the gate output ([5201e03](https://github.com/pereira-a/pear-asdlc/commit/5201e03e0093d72c4f952e056cded99c18eb432c))
* **cli:** give the open run the review and unverified lines ([175df0c](https://github.com/pereira-a/pear-asdlc/commit/175df0c904b5f6cb53cb2595bdeb31881284ad25))
* **cli:** keep pr.md unchanged in other phase sessions ([38676c6](https://github.com/pereira-a/pear-asdlc/commit/38676c689e51a8f197c5d3e087b1ff9f441e64af))
* **cli:** keep readable gate rows beside problems ([6e36ecf](https://github.com/pereira-a/pear-asdlc/commit/6e36ecf8d96561e397c73ec2045196f036570bdc))
* **cli:** match link brackets and skip code spans in emphasis ([c8a99b8](https://github.com/pereira-a/pear-asdlc/commit/c8a99b83b0eaa88393d990ded1fc2e2a752cabdd))
* **cli:** show the columns of a table without rows ([3a4d641](https://github.com/pereira-a/pear-asdlc/commit/3a4d641d186daf9b0643fc5eb0aa2cfd8ecf4e13))


### Miscellaneous Chores

* release 1.0.0 ([3d31f0b](https://github.com/pereira-a/pear-asdlc/commit/3d31f0baa753aca0dff93f68a60bc0e8d62286c0))
