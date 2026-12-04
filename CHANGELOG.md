# [1.42.0](https://github.com/litara-app/litara/compare/v1.41.1...v1.42.0) (2026-12-03)

Final Litara v1 release. Litara v1 is no longer supported.

Litara 2.0 is the way forward; it is not an automatic upgrade. It is a rebuild
with a new database, published as `ghcr.io/litara-app/litara-server`. Follow
the [migration guide](https://github.com/litara-app/litara/blob/main/docs/migrating-from-v1.md)
to move to it.

### Features

* web: dismissible end-of-support banner linking to the migration guide; the
  notice stays on the admin About page after it is closed
* api: the update check never offers a 2.x (or later) release as an update to
  a v1 server

## [1.41.1](https://github.com/litara-app/litara/compare/v1.41.0...v1.41.1) (2026-05-30)


### Bug Fixes

* book review on mobile library selector ([b64e086](https://github.com/litara-app/litara/commit/b64e086e95da228f9d1a17263e7e518da30b3b7f))
* format fix ([1f79e49](https://github.com/litara-app/litara/commit/1f79e497430712a1cf92b793ee20115a4ec95fe4))

# [1.41.0](https://github.com/litara-app/litara/compare/v1.40.0...v1.41.0) (2026-05-30)


### Bug Fixes

* fixing up tests ([e9058b9](https://github.com/litara-app/litara/commit/e9058b97afa0f53407173543a00bddffaa94dd50))
* tests fix ([e4da597](https://github.com/litara-app/litara/commit/e4da597c5a71d3768c5d0247a7a709856b963e34))


### Features

* match by hash to allow updated file paths ([4a6af0c](https://github.com/litara-app/litara/commit/4a6af0c9d58f1dfbf783d7b02449387a206b0101))

# [1.40.0](https://github.com/litara-app/litara/compare/v1.39.2...v1.40.0) (2026-05-15)


### Bug Fixes

* archive.org trusted source for author photos ([5795e18](https://github.com/litara-app/litara/commit/5795e185ce72991951736358591300dca25b958a))
* dockerfile merge conflict ([0144891](https://github.com/litara-app/litara/commit/014489158530b7b9e2234885ee4c8e5f068d2b64))


### Features

* adding in audnexus, remove playwrite, don't apply empty author ([ba75345](https://github.com/litara-app/litara/commit/ba7534500dadeeeee2b6ec01b0697109105ef1f7))

## [1.39.2](https://github.com/litara-app/litara/compare/v1.39.1...v1.39.2) (2026-05-14)


### Bug Fixes

* another dockerfile fix ([2d49b66](https://github.com/litara-app/litara/commit/2d49b66302b5a10ac7f096a446b40f6a9efd6ffc))

## [1.39.1](https://github.com/litara-app/litara/compare/v1.39.0...v1.39.1) (2026-05-14)


### Bug Fixes

* another build fix, adding in action lint ([fcf238e](https://github.com/litara-app/litara/commit/fcf238ece0e819b32c71e985892c438248b92b54))
* fixing arm64 build ([bbf583a](https://github.com/litara-app/litara/commit/bbf583aa7297de389f6392da3df242d568d3704f))

# [1.39.0](https://github.com/litara-app/litara/compare/v1.38.0...v1.39.0) (2026-05-14)


### Bug Fixes

* eslint fixes ([49c2789](https://github.com/litara-app/litara/commit/49c278949d1f9fa0810e216a0447cf64b07d1adb))
* fixing lint errors ([6c4a86c](https://github.com/litara-app/litara/commit/6c4a86cf89d19c96bac1a8f6294a7d05c48d0dce))
* fixing metadata tests and ensure that field sources overide values ([d462024](https://github.com/litara-app/litara/commit/d462024cbcb0724758f87fa7a3014163bed47b7f))
* more lint fixes ([d1fb71c](https://github.com/litara-app/litara/commit/d1fb71c37500b2f4ba439b9b3eae6bc79d09c8d1))
* more lint fixes, pin eslint version ([ca20a34](https://github.com/litara-app/litara/commit/ca20a349b6a8d1c9cee3ca12d8c4b0081b7fe5f8))
* more test fixes ([d5ec9a2](https://github.com/litara-app/litara/commit/d5ec9a25f4aba2db729817d67917bb1e6231dc78))


### Features

* allow cover replacement ([c8460fa](https://github.com/litara-app/litara/commit/c8460fafb9c2f8f3e677c907c6bc6f739aff469d))
* goodreads may block scraping, adding playwrite to mimic user interaction ([0f76307](https://github.com/litara-app/litara/commit/0f76307ba8846b6ca51d9de3d07888446fe5e7f3))

# [1.38.0](https://github.com/litara-app/litara/compare/v1.37.0...v1.38.0) (2026-05-13)


### Features

* update metadata on mobile, bug fixes ([7e95eb0](https://github.com/litara-app/litara/commit/7e95eb05485ab47fc99db0343534a06de3d58dc0))

# [1.37.0](https://github.com/litara-app/litara/compare/v1.36.1...v1.37.0) (2026-05-13)


### Bug Fixes

* changing api response, and adding docs ([d5cf9a7](https://github.com/litara-app/litara/commit/d5cf9a764e971e3c4605ee82aeef7fe9c9db3de0))


### Features

* adding in ability to pull complete series information ([ac7f492](https://github.com/litara-app/litara/commit/ac7f492643d815959b847ecca0484ad9f5d0bd18))

## [1.36.1](https://github.com/litara-app/litara/compare/v1.36.0...v1.36.1) (2026-05-11)


### Bug Fixes

* fixing author page timeout crash, file cleanup ([6f68217](https://github.com/litara-app/litara/commit/6f682171aba752c7f95d529fe18311a868ad7c5f))

# [1.36.0](https://github.com/litara-app/litara/compare/v1.35.0...v1.36.0) (2026-05-09)


### Bug Fixes

* podcast tweaks to subscription ([ea0ce10](https://github.com/litara-app/litara/commit/ea0ce105d30bf310ff8a56a02e6c362801662568))


### Features

* adding in podcast enable to setup stepper ([8850175](https://github.com/litara-app/litara/commit/8850175ffb3151e3cb00963c6924bd41f9b58b49))

# [1.35.0](https://github.com/litara-app/litara/compare/v1.34.1...v1.35.0) (2026-05-04)


### Features

* adding in podcast archiving and playback ([845df07](https://github.com/litara-app/litara/commit/845df07653a1961386a60a23c62202462c4e14a1))

## [1.34.1](https://github.com/litara-app/litara/compare/v1.34.0...v1.34.1) (2026-05-02)


### Bug Fixes

* removing expo audio plugin ([841e8c8](https://github.com/litara-app/litara/commit/841e8c861d583755abdb1375ae5c1dc0f9e36d9b))

# [1.34.0](https://github.com/litara-app/litara/compare/v1.33.1...v1.34.0) (2026-05-02)


### Bug Fixes

* switching to react-native-track-player ([17b956c](https://github.com/litara-app/litara/commit/17b956ce877bc3ca4461f7a169e203f94ff31f6d))


### Features

* adding in filters and other functions to mobile ([3fee637](https://github.com/litara-app/litara/commit/3fee637303fd8a88ce57489a9b5e32598cb75090))

## [1.33.1](https://github.com/litara-app/litara/compare/v1.33.0...v1.33.1) (2026-04-29)


### Bug Fixes

* bcrypt koreader password hash for better security ([b02e9f8](https://github.com/litara-app/litara/commit/b02e9f87adda62c2d233381fa476621a17c11a5e))

# [1.33.0](https://github.com/litara-app/litara/compare/v1.32.0...v1.33.0) (2026-04-28)


### Features

* audiobook download, annotations audiobooks, mobile fixes ([ebd3cbf](https://github.com/litara-app/litara/commit/ebd3cbff2448e8d4b59ff726134bea9ad3f548ea))

# [1.32.0](https://github.com/litara-app/litara/compare/v1.31.0...v1.32.0) (2026-04-26)


### Features

* allow 30 day login for web/mobile ([df39c2a](https://github.com/litara-app/litara/commit/df39c2a140023fefbeb5624042f15b2655812650))

# [1.31.0](https://github.com/litara-app/litara/compare/v1.30.0...v1.31.0) (2026-04-25)


### Bug Fixes

* lazy getter pattern ([2c3baf7](https://github.com/litara-app/litara/commit/2c3baf77ad87c30e1b391f10263acdae524f1312))
* lazy getter pattern ([266f560](https://github.com/litara-app/litara/commit/266f56084ae539202db21f475df3c672aa711320))
* library scan kicked off in background ([e04a62f](https://github.com/litara-app/litara/commit/e04a62ff10a1405e1f5c2ad4bfa3c8a588643055))
* library scanner will still show scanning audiobooks ([4263068](https://github.com/litara-app/litara/commit/42630687372abeb7bcf373bba9db541aa1f2dc6c))
* memory usage optimization ([552be52](https://github.com/litara-app/litara/commit/552be5281a433e3f079c9e9c422a5744e8ea5208))
* tweaks and fix tests ([e9f3b7d](https://github.com/litara-app/litara/commit/e9f3b7db0d93cc0153cac8cdb724399e3bf4a86a))


### Features

* adding basic audiobook support with player ([7c457de](https://github.com/litara-app/litara/commit/7c457dea952aae950bebe6bf9f12d380aff632a2))
* preview reorganize of files ([9be9092](https://github.com/litara-app/litara/commit/9be90926fad57ba8ba04c98597b99dee0db91557))

# [1.30.0](https://github.com/litara-app/litara/compare/v1.29.0...v1.30.0) (2026-04-21)


### Features

* lots of UI tweaks and cleanup ([bb037e9](https://github.com/litara-app/litara/commit/bb037e9dee44349f18647d55c120869088f31b9c))

# [1.29.0](https://github.com/litara-app/litara/compare/v1.28.1...v1.29.0) (2026-04-21)


### Features

* moving search over to a spotlight element with keybind ([ead006b](https://github.com/litara-app/litara/commit/ead006b118e21c2266636dab3369f6a24c4d20b0))

## [1.28.1](https://github.com/litara-app/litara/compare/v1.28.0...v1.28.1) (2026-04-20)


### Bug Fixes

* performance fixes for larger libraries ([22a8497](https://github.com/litara-app/litara/commit/22a84973169d41e1525d5717872a55c037062a52))
* wrapping epub scanner with error handling for malformed epubs ([e7a86c9](https://github.com/litara-app/litara/commit/e7a86c9d26b254c3476b3026ba253f62befd1b16))

# [1.28.0](https://github.com/litara-app/litara/compare/v1.27.0...v1.28.0) (2026-04-20)


### Features

* adding basic library statistics/graphs/charts ([03e07ff](https://github.com/litara-app/litara/commit/03e07ffa2f74727fa15cb6d86b681559dc357f42))

# [1.27.0](https://github.com/litara-app/litara/compare/v1.26.1...v1.27.0) (2026-04-17)


### Features

* splitting reading progress into web and koreader ([65fad33](https://github.com/litara-app/litara/commit/65fad33da6bd7c74c976d79fca7ef07effce8da5))

## [1.26.1](https://github.com/litara-app/litara/compare/v1.26.0...v1.26.1) (2026-04-14)


### Bug Fixes

* opds behind proxy was giving redirect error ([922e020](https://github.com/litara-app/litara/commit/922e020f0322fb42ff6ee9d6f77cbf7a51b89753))

# [1.26.0](https://github.com/litara-app/litara/compare/v1.25.0...v1.26.0) (2026-04-13)


### Features

* bulk operations on books via multi-select ([7995f6b](https://github.com/litara-app/litara/commit/7995f6b305cf8e4c7681243422bec111958a5536))

# [1.25.0](https://github.com/litara-app/litara/compare/v1.24.0...v1.25.0) (2026-04-12)


### Bug Fixes

* changing book status was not firing in certain situations ([974e2dc](https://github.com/litara-app/litara/commit/974e2dc82454d10c6dd57664bb8f9cb2b24ea90c))
* fix wording on author enrichment ([da8de30](https://github.com/litara-app/litara/commit/da8de30db1b3466835f37dabfa109f82589e653a))


### Features

* reading queue ([818d35e](https://github.com/litara-app/litara/commit/818d35e2f22bd6b8faa092581c14107cbd084342))

# [1.24.0](https://github.com/litara-app/litara/compare/v1.23.0...v1.24.0) (2026-04-11)


### Bug Fixes

* merge conflict fix ([59b64e0](https://github.com/litara-app/litara/commit/59b64e0c8eccaf100081d2831997f59ff0ff870b))


### Features

* authors view and author data enrichment ([e9a7d38](https://github.com/litara-app/litara/commit/e9a7d38f1baff04209a3e0d65d029b8696a324d8))

# [1.23.0](https://github.com/litara-app/litara/compare/v1.22.0...v1.23.0) (2026-04-11)


### Features

* library backup and library re-organize ([e2ca930](https://github.com/litara-app/litara/commit/e2ca930a48f7c89171335d99cf3862df5f19c4c1))
* view book series directly in book modal ([84b56b6](https://github.com/litara-app/litara/commit/84b56b686b239c16920d2e35bf3377e7867f53c1))

# [1.22.0](https://github.com/litara-app/litara/compare/v1.21.0...v1.22.0) (2026-04-10)


### Features

* improved book filter, mobile series page add ([a4d5d3d](https://github.com/litara-app/litara/commit/a4d5d3d317647bb662347d3c918d12490a73180b))

# [1.21.0](https://github.com/litara-app/litara/compare/v1.20.0...v1.21.0) (2026-04-09)


### Features

* adding in koreader sync server ability ([e1b3b64](https://github.com/litara-app/litara/commit/e1b3b6487e3eeaa6ca51c5a82826ea8082d236ce))

# [1.20.0](https://github.com/litara-app/litara/compare/v1.19.0...v1.20.0) (2026-04-08)


### Bug Fixes

* loosening security rules to allow viewing site on http instead of https only ([c922ed3](https://github.com/litara-app/litara/commit/c922ed31590d8acfc286011d8cfcf84fa55da689))


### Features

* more detailed setup process, better password reset process ([58de2c7](https://github.com/litara-app/litara/commit/58de2c70a0090b1512eb1ab763a8a18b2860c3a6))

# [1.19.0](https://github.com/litara-app/litara/compare/v1.18.0...v1.19.0) (2026-04-08)


### Features

* ability to write metadata back to epub ([fb4c399](https://github.com/litara-app/litara/commit/fb4c39992f29b2236c44cc8ec898ae3baa167f3c))
* metadata write to ebup, book drop ([ae10ee0](https://github.com/litara-app/litara/commit/ae10ee0deffe91a3148b29bce6492daf5a05450e))

# [1.18.0](https://github.com/litara-app/litara/compare/v1.17.0...v1.18.0) (2026-04-05)


### Features

* ability to write metadata back to epub ([431e0ae](https://github.com/litara-app/litara/commit/431e0ae9f77117e0352ceab8c824cda7884bb222))

# [1.17.0](https://github.com/litara-app/litara/compare/v1.16.0...v1.17.0) (2026-04-04)


### Features

* write sidecar directly to disk, other metadata tweaks, default library removal ([4ededee](https://github.com/litara-app/litara/commit/4ededee7521e9562354a75cbd9df84b403cdce4c))
* write sidecar directly to disk, other metadata tweaks, default library removal ([e135740](https://github.com/litara-app/litara/commit/e135740d36e1a1439d1496ab81aa91ff2cc348b4))
* write sidecar directly to disk, other metadata tweaks, default library removal ([2c08487](https://github.com/litara-app/litara/commit/2c08487a2162e5467f3c6049e8d42e4d3778b55a))
* write sidecar directly to disk, other metadata tweaks, default library removal ([357485e](https://github.com/litara-app/litara/commit/357485e3de16d376c3b0ee254b7372ad6aa01c90))
* write sidecar directly to disk, other metadata tweaks, default library removal ([439a72b](https://github.com/litara-app/litara/commit/439a72be748e29c94e947b7399549e56c73f8ad2))

# [1.16.0](https://github.com/litara-app/litara/compare/v1.15.3...v1.16.0) (2026-04-04)


### Features

* mobile application updates, expose server version route ([2991bb7](https://github.com/litara-app/litara/commit/2991bb7d94557cdd10c0b9e1778ff61af259e6c6))

## [1.15.3](https://github.com/litara-app/litara/compare/v1.15.2...v1.15.3) (2026-04-03)


### Bug Fixes

* allow force docker build runs ([db23f9d](https://github.com/litara-app/litara/commit/db23f9d503cb3635afb18b4600fbdf15348bb2ac))
* allow force docker build runs ([f39e427](https://github.com/litara-app/litara/commit/f39e427686d2dcf7db57ae6ae4138fe427a54482))
* reverting dockerfile changes ([b1b4641](https://github.com/litara-app/litara/commit/b1b46410236668f81a7983b8da06e9c41bc11654))

## [1.15.2](https://github.com/litara-app/litara/compare/v1.15.1...v1.15.2) (2026-04-02)


### Bug Fixes

* another dockerfile fix ([6db76f6](https://github.com/litara-app/litara/commit/6db76f695b2a4ab2a912ea8a0bf72f073334a022))

## [1.15.1](https://github.com/litara-app/litara/compare/v1.15.0...v1.15.1) (2026-04-02)


### Bug Fixes

* dockerfile arm build fix ([1775ab4](https://github.com/litara-app/litara/commit/1775ab47ffef6654de07f7d660b9e2f8ee72b116))

# [1.15.0](https://github.com/litara-app/litara/compare/v1.14.0...v1.15.0) (2026-04-02)


### Features

* initial mobile app ([8a144fb](https://github.com/litara-app/litara/commit/8a144fb63a4bfddb07b7d796ac1305a2352ff6c7))

# [1.14.0](https://github.com/litara-app/litara/compare/v1.13.0...v1.14.0) (2026-03-31)


### Features

* annotations, notes, bookmarks ([f2e8b91](https://github.com/litara-app/litara/commit/f2e8b919c02fafbad8359ff568c2c24d427752ca))

# [1.13.0](https://github.com/litara-app/litara/compare/v1.12.0...v1.13.0) (2026-03-31)


### Features

* adding in password change ability ([b4f1c8e](https://github.com/litara-app/litara/commit/b4f1c8e84e4bcb699a5b794284f2475af53bcc54))

# [1.12.0](https://github.com/litara-app/litara/compare/v1.11.2...v1.12.0) (2026-03-30)


### Features

* add in basic filter, add in quick actions to book card ([2972809](https://github.com/litara-app/litara/commit/29728099f63bdf084ce37700924201ef7a3563f5))

## [1.11.2](https://github.com/litara-app/litara/compare/v1.11.1...v1.11.2) (2026-03-29)


### Bug Fixes

* version mismatch fix and ui tweaks + refactor ([85054cf](https://github.com/litara-app/litara/commit/85054cfdbce99f57f92c6d3a45824e686ac8ca38))

## [1.11.1](https://github.com/litara-app/litara/compare/v1.11.0...v1.11.1) (2026-03-28)


### Bug Fixes

* more security exceptions for ereader ([cc88d6d](https://github.com/litara-app/litara/commit/cc88d6daf0da22947518d1226d6e15ce0d341dc1))

# [1.11.0](https://github.com/litara-app/litara/compare/v1.10.0...v1.11.0) (2026-03-28)


### Features

* adding version checker ([d037e43](https://github.com/litara-app/litara/commit/d037e43d8dfe4f840fd6ab1ade18a771ad1e5f64))

# [1.10.0](https://github.com/litara-app/litara/compare/v1.9.0...v1.10.0) (2026-03-28)


### Features

* metadata matching, small fixes ([7c82e46](https://github.com/litara-app/litara/commit/7c82e4663dd13359be8c83aa38e6d3808e549ac1))

# [1.9.0](https://github.com/litara-app/litara/compare/v1.8.0...v1.9.0) (2026-03-27)


### Features

* in browser reader via foliate-js, cleanup of frontend ([a1d28bd](https://github.com/litara-app/litara/commit/a1d28bdd4a186a2e624a5a2a1947e4348a7a18f0))

# [1.8.0](https://github.com/litara-app/litara/compare/v1.7.0...v1.8.0) (2026-03-27)


### Features

* initial cbz support (needs testing) ([babc6de](https://github.com/litara-app/litara/commit/babc6def221309dc2e22c2412d5d732ec6aa043b))

# [1.7.0](https://github.com/litara-app/litara/compare/v1.6.0...v1.7.0) (2026-03-26)


### Bug Fixes

* cleaning up dashboard modal to prevent excessive rerenders ([63b4153](https://github.com/litara-app/litara/commit/63b4153bace132594f20d7c6397785c713e5cb57))
* fixing tests to expect more epubs since we added more books ([0e3284b](https://github.com/litara-app/litara/commit/0e3284b234e0fbb288d2abbae1a8655c687e9b24))
* missing import adding pre-commit checks for tsc errors ([84f0569](https://github.com/litara-app/litara/commit/84f056951ff8c69edc841a475b63b8546aa8bf50))
* test fixes ([3c88bc0](https://github.com/litara-app/litara/commit/3c88bc0821756c938205b618c56ef309432596ff))


### Features

* adding basic opds v1 and v2 implementation ([e28c542](https://github.com/litara-app/litara/commit/e28c54280c6748c3d3178d249ea5f2d9525b4cab))
* adding email book sending ([ef5cb8d](https://github.com/litara-app/litara/commit/ef5cb8df41108665cfd6e5ce9579784083a3e76d))
* adding hardcover to metadata sources ([94e6851](https://github.com/litara-app/litara/commit/94e685110e6dca27cc8e606f743b5d433fd1ec04))
* adding in series page to show book series ([0c26678](https://github.com/litara-app/litara/commit/0c26678ec6b8ec2f09fdbe66ef869b248c49f1b3))
* better metadata, more tests, misc fixes ([1426447](https://github.com/litara-app/litara/commit/14264476f4a5fb2ef0411bd249a6c508891df5c5))
* better metadata, more tests, misc fixes ([cfb0cbd](https://github.com/litara-app/litara/commit/cfb0cbd0ec43971f0b81f9f7efa570efeb2bb556))
* better metadata, more tests, misc fixes ([49288b0](https://github.com/litara-app/litara/commit/49288b0323001fcf9ca521db4761a752aba8da5b))
* better metadata, more tests, misc fixes ([0134554](https://github.com/litara-app/litara/commit/013455496eefb3aacfb5a99b7cbe430805f24a46))
* better metadata, more tests, misc fixes ([a0da242](https://github.com/litara-app/litara/commit/a0da242be6a7d3bd585b3ff79fb0264983cf05b2))
* dark mode, e2e tests for web ([6dc58b9](https://github.com/litara-app/litara/commit/6dc58b95fc523dfac510620a34586b63a197970a))

# [1.6.0](https://github.com/litara-app/litara/compare/v1.5.0...v1.6.0) (2026-03-26)


### Bug Fixes

* test fixes ([efd331d](https://github.com/litara-app/litara/commit/efd331d023e1abf76c5412c2f3edc81ae22899dd))


### Features

* adding hardcover to metadata sources ([2af6761](https://github.com/litara-app/litara/commit/2af6761e2b61694d76839955aa6c601f78a88f3b))

# [1.5.0](https://github.com/litara-app/litara/compare/v1.4.0...v1.5.0) (2026-03-25)


### Bug Fixes

* fixing tests to expect more epubs since we added more books ([563920e](https://github.com/litara-app/litara/commit/563920e8b5162944ba6244c56a7a5aece1253c7a))


### Features

* adding in series page to show book series ([792c53b](https://github.com/litara-app/litara/commit/792c53ba1fa8b0b7667463b8e8fc967a41e0d4bf))

# [1.4.0](https://github.com/litara-app/litara/compare/v1.3.0...v1.4.0) (2026-03-24)


### Features

* dark mode, e2e tests for web ([2f46859](https://github.com/litara-app/litara/commit/2f468598bf75d18edebbb8c07ce400652029554e))

# [1.3.0](https://github.com/litara-app/litara/compare/v1.2.0...v1.3.0) (2026-03-24)


### Features

* adding email book sending ([5a7b3c8](https://github.com/litara-app/litara/commit/5a7b3c84104ac2054451e9cbc89e20e154295a25))

# [1.2.0](https://github.com/litara-app/litara/compare/v1.1.1...v1.2.0) (2026-03-22)


### Features

* adding basic opds v1 and v2 implementation ([eddc686](https://github.com/litara-app/litara/commit/eddc68681e37219f88d945acf59781fc2896da33))

## [1.1.1](https://github.com/litara-app/litara/compare/v1.1.0...v1.1.1) (2026-03-20)


### Bug Fixes

* missing import adding pre-commit checks for tsc errors ([165b33e](https://github.com/litara-app/litara/commit/165b33e2bf479f34bd911387797abc4d67710d43))

# [1.1.0](https://github.com/litara-app/litara/compare/v1.0.2...v1.1.0) (2026-03-20)


### Features

* better metadata, more tests, misc fixes ([b721f0f](https://github.com/litara-app/litara/commit/b721f0fe4fb0199bf97710921b34bfeb87e2d1ff))
* better metadata, more tests, misc fixes ([f524d16](https://github.com/litara-app/litara/commit/f524d1614bb9b0acbd8bed974d99d7c62b6de250))
* better metadata, more tests, misc fixes ([fa33c23](https://github.com/litara-app/litara/commit/fa33c239a482ea60f02a6442fe4a4535473a5398))
* better metadata, more tests, misc fixes ([2cad21d](https://github.com/litara-app/litara/commit/2cad21da0a385328087e212d514f97ed49a42450))
* better metadata, more tests, misc fixes ([c865c9a](https://github.com/litara-app/litara/commit/c865c9a8d3dbd9f57947637f88f0a18772d3486e))

## [1.0.2](https://github.com/litara-app/litara/compare/v1.0.1...v1.0.2) (2026-03-17)


### Bug Fixes

* another dockerfile fix ([d0f8f31](https://github.com/litara-app/litara/commit/d0f8f31214cf3953d710f936e4a3f93d4909e7cb))

## [1.0.1](https://github.com/litara-app/litara/compare/v1.0.0...v1.0.1) (2026-03-17)


### Bug Fixes

* another tweak of the dockerfile ([15d6dd7](https://github.com/litara-app/litara/commit/15d6dd791f5ae4c9dbaea682f8e88bdcd88f5975))

# 1.0.0 (2026-03-17)


### Bug Fixes

* adding pr checks, release only runs on main, ignore changelog ([7b8e9bb](https://github.com/litara-app/litara/commit/7b8e9bb868e3c5e3aa4ec9800470bc9509660260))
* another fix for ci ([3575d08](https://github.com/litara-app/litara/commit/3575d082ca0abedc471d06acad1b15201a4fe1fe))
* commitlint fix ([9948190](https://github.com/litara-app/litara/commit/994819078846961bb84543b312d05ba7b74812cf))
* fixing ci/cd and deps, docker app path, docs ([d35154c](https://github.com/litara-app/litara/commit/d35154ce9dd8f5b97af22cfd227142fbafac13c6))


### Features

* initial commit with basic ebook server complete ([f775540](https://github.com/litara-app/litara/commit/f775540be9251fbc2420c8f21ca71b2dd2238784))
* initial commit with basic ebook server complete ([52fcfeb](https://github.com/litara-app/litara/commit/52fcfeb17623afdb20e22843b62e7090a41e09f8))
