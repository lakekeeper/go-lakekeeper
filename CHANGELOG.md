# Changelog

## [0.2.0](https://github.com/lakekeeper/go-lakekeeper/compare/v0.1.0...v0.2.0) (2026-12-27)


### ⚠ BREAKING CHANGES

* **core:** fetch the first token lazily in TokenSourceAuthSource
* support Lakekeeper+ in the SDK and lkctl ([#113](https://github.com/lakekeeper/go-lakekeeper/issues/113))
* deep resource façades as the only way lkctl reaches the Management API ([#60](https://github.com/lakekeeper/go-lakekeeper/issues/60))
* return one APIError with status and error chain from façades ([#54](https://github.com/lakekeeper/go-lakekeeper/issues/54))
* regenerate management SDK with openapi-generator v7.27.0 ([#53](https://github.com/lakekeeper/go-lakekeeper/issues/53))
* regenerate management SDK from the Lakekeeper v0.15.0 spec with minimal preprocessing ([#25](https://github.com/lakekeeper/go-lakekeeper/issues/25))

### Features

* add delete profile builders, UpdateDeleteProfile façade and discriminator constants ([#67](https://github.com/lakekeeper/go-lakekeeper/issues/67)) ([a9e10c1](https://github.com/lakekeeper/go-lakekeeper/commit/a9e10c1c93fc222410ce2c597bded999da1c0e2b))
* add Users façade and lkctl commands for user search, actions and role listing ([#83](https://github.com/lakekeeper/go-lakekeeper/issues/83)) ([3d72490](https://github.com/lakekeeper/go-lakekeeper/commit/3d7249040414f07644f940f598538e2fe77c3511))
* **client:** add WithHTTPClient and normalize the base URL ([#64](https://github.com/lakekeeper/go-lakekeeper/issues/64)) ([ec72632](https://github.com/lakekeeper/go-lakekeeper/commit/ec72632649a6dfc7df06ffc1575e5348c3b8c105))
* **client:** send a resource indicator in the client credentials flow with WithResource and NewWithClientCredentials ([db91069](https://github.com/lakekeeper/go-lakekeeper/commit/db9106988b90fad26f564ce66bfedc94988e5ddd))
* **core:** add NewClientCredentialsAuthSource, which fetches the first token and keeps refreshing after its context ends ([101dc35](https://github.com/lakekeeper/go-lakekeeper/commit/101dc35633788667e0fe8e33fe7c72c7f480cdce))
* **core:** add ReuseIDTokenSource, which refreshes before the ID token expires ([101dc35](https://github.com/lakekeeper/go-lakekeeper/commit/101dc35633788667e0fe8e33fe7c72c7f480cdce))
* **core:** add TokenSourceAuthSource, keeping OAuthClientCredentialsAuthSource as a deprecated alias ([101dc35](https://github.com/lakekeeper/go-lakekeeper/commit/101dc35633788667e0fe8e33fe7c72c7f480cdce))
* **core:** choose whether TokenSourceAuthSource sends the access or the ID token ([101dc35](https://github.com/lakekeeper/go-lakekeeper/commit/101dc35633788667e0fe8e33fe7c72c7f480cdce))
* **core:** fetch the first token lazily in TokenSourceAuthSource ([101dc35](https://github.com/lakekeeper/go-lakekeeper/commit/101dc35633788667e0fe8e33fe7c72c7f480cdce))
* **core:** let NewClientCredentialsAuthSource send the ID token ([101dc35](https://github.com/lakekeeper/go-lakekeeper/commit/101dc35633788667e0fe8e33fe7c72c7f480cdce))
* **core:** log in a service account with a signed JWT (JWT bearer grant) ([#158](https://github.com/lakekeeper/go-lakekeeper/issues/158)) ([ee4f6d9](https://github.com/lakekeeper/go-lakekeeper/commit/ee4f6d9d26167e7dfa4828ba2da270ae5f774b3d))
* deep resource façades as the only way lkctl reaches the Management API ([#60](https://github.com/lakekeeper/go-lakekeeper/issues/60)) ([18d7739](https://github.com/lakekeeper/go-lakekeeper/commit/18d7739a53110bdb57c3801f917c0c4c258dc807))
* **lkctl:** send a resource indicator with --resource or LAKEKEEPER_RESOURCE in oauth2 mode ([db91069](https://github.com/lakekeeper/go-lakekeeper/commit/db9106988b90fad26f564ce66bfedc94988e5ddd))
* regenerate management SDK from the Lakekeeper v0.15.0 spec with minimal preprocessing ([#25](https://github.com/lakekeeper/go-lakekeeper/issues/25)) ([026472b](https://github.com/lakekeeper/go-lakekeeper/commit/026472b87e30afcb01719a78b74d79673ff70da7))
* regenerate management SDK with openapi-generator v7.27.0 ([#53](https://github.com/lakekeeper/go-lakekeeper/issues/53)) ([bf6596a](https://github.com/lakekeeper/go-lakekeeper/commit/bf6596a42f5fe845b285746e0e4e3cde2ed6d63e))
* return one APIError with status and error chain from façades ([#54](https://github.com/lakekeeper/go-lakekeeper/issues/54)) ([acf3795](https://github.com/lakekeeper/go-lakekeeper/commit/acf3795e13f8ca40d861d3988beb164f85d8c71f))
* support Lakekeeper+ in the SDK and lkctl ([#113](https://github.com/lakekeeper/go-lakekeeper/issues/113)) ([7ffef56](https://github.com/lakekeeper/go-lakekeeper/commit/7ffef56ea8fce0b12daaae0f27deaa115ecfcf26))


### Bug Fixes

* address review findings on the unified APIError ([#61](https://github.com/lakekeeper/go-lakekeeper/issues/61)) ([9051d43](https://github.com/lakekeeper/go-lakekeeper/commit/9051d433725be07250665847b5fb54f17f188e49))
* **client:** refresh the catalog's token from the auth source ([101dc35](https://github.com/lakekeeper/go-lakekeeper/commit/101dc35633788667e0fe8e33fe7c72c7f480cdce))
* **client:** retry a failed auth source only when the token endpoint may recover ([101dc35](https://github.com/lakekeeper/go-lakekeeper/commit/101dc35633788667e0fe8e33fe7c72c7f480cdce))
* **client:** send the token requests of the client credentials flow through the WithHTTPClient client ([db91069](https://github.com/lakekeeper/go-lakekeeper/commit/db9106988b90fad26f564ce66bfedc94988e5ddd))
* **core:** always send the Bearer scheme from TokenSourceAuthSource, and refuse access tokens of other types ([101dc35](https://github.com/lakekeeper/go-lakekeeper/commit/101dc35633788667e0fe8e33fe7c72c7f480cdce))
* **core:** bound the client-credentials token fetch with a 30 s default timeout ([101dc35](https://github.com/lakekeeper/go-lakekeeper/commit/101dc35633788667e0fe8e33fe7c72c7f480cdce))
* **core:** stop waiting for a token when the request's context is done ([101dc35](https://github.com/lakekeeper/go-lakekeeper/commit/101dc35633788667e0fe8e33fe7c72c7f480cdce))
* decode oneOf unions by discriminator and tolerate unknown response fields and enum values ([#16](https://github.com/lakekeeper/go-lakekeeper/issues/16)) ([f8aca55](https://github.com/lakekeeper/go-lakekeeper/commit/f8aca55e113652b702e8e1574629c81d933c52db))
* **deps:** update go-modules (non-major) ([#46](https://github.com/lakekeeper/go-lakekeeper/issues/46)) ([e221bac](https://github.com/lakekeeper/go-lakekeeper/commit/e221bace87d2e2c9e0f7627439cdb9edbb36eefc))
* **deps:** update module github.com/apache/iceberg-go to v0.8.0 ([#117](https://github.com/lakekeeper/go-lakekeeper/issues/117)) ([2e4ec57](https://github.com/lakekeeper/go-lakekeeper/commit/2e4ec5724a7bc2beb50708298c83bdeac043a3e0))
* **deps:** update module github.com/golang-jwt/jwt/v5 to v5.4.0 ([#163](https://github.com/lakekeeper/go-lakekeeper/issues/163)) ([497e094](https://github.com/lakekeeper/go-lakekeeper/commit/497e0944b8798f48e4a37565ed68a85277eddcc4))
* **deps:** update module go.yaml.in/yaml/v3 to v4 ([#138](https://github.com/lakekeeper/go-lakekeeper/issues/138)) ([0853a9f](https://github.com/lakekeeper/go-lakekeeper/commit/0853a9f2b1d7b57d863527c2e30c39d097003439))
* **deps:** update module golang.org/x/oauth2 to v0.38.0 ([#55](https://github.com/lakekeeper/go-lakekeeper/issues/55)) ([04f55f4](https://github.com/lakekeeper/go-lakekeeper/commit/04f55f43369a5dbd23fc454b5a0b58213ce7ce16))
* resolve latest kind version before kind-action in nightly ([#24](https://github.com/lakekeeper/go-lakekeeper/issues/24)) ([a0b6102](https://github.com/lakekeeper/go-lakekeeper/commit/a0b6102aef12a4bf04fcd50ffb1355c686f43d98))


### Documentation

* add architecture diagrams ([#85](https://github.com/lakekeeper/go-lakekeeper/issues/85)) ([0fda2c1](https://github.com/lakekeeper/go-lakekeeper/commit/0fda2c12bf2266b029810d34fa62471c8a98b506))
* **diagrams:** render every diagram with Archify 3.3.5 ([#153](https://github.com/lakekeeper/go-lakekeeper/issues/153)) ([da42670](https://github.com/lakekeeper/go-lakekeeper/commit/da42670a1e52498ddaa2892a26f16f2e6dc5d45c))
* fix agent config drift and allow --force-with-lease on development branches ([#170](https://github.com/lakekeeper/go-lakekeeper/issues/170)) ([3ebc882](https://github.com/lakekeeper/go-lakekeeper/commit/3ebc8822f9cceee74dd19295325e43d5b1267516))
* point graphify users to the agent setup ([#105](https://github.com/lakekeeper/go-lakekeeper/issues/105)) ([a8f2772](https://github.com/lakekeeper/go-lakekeeper/commit/a8f2772a874988fa29627d951e0acf38d68ce193))
* use OAuthClientCredentialsAuthSource in README and architecture ([#66](https://github.com/lakekeeper/go-lakekeeper/issues/66)) ([3fb347f](https://github.com/lakekeeper/go-lakekeeper/commit/3fb347f8f3c96e65638f4b76253c0f824ab0175f))


### Miscellaneous Chores

* Add CODEOWNERS ([#139](https://github.com/lakekeeper/go-lakekeeper/issues/139)) ([f7dac46](https://github.com/lakekeeper/go-lakekeeper/commit/f7dac46c1f78fe546201e6a88bfeddee5332440b))
* add make cover and post unit test coverage to the job summary ([#84](https://github.com/lakekeeper/go-lakekeeper/issues/84)) ([f5facc0](https://github.com/lakekeeper/go-lakekeeper/commit/f5facc03024d997bdd78ff99e65b58d1d8b23062))
* add shared .claude/settings.json with deny rules ([#22](https://github.com/lakekeeper/go-lakekeeper/issues/22)) ([c0fca4c](https://github.com/lakekeeper/go-lakekeeper/commit/c0fca4c66164f838ebf8c07e2abd8efabd2c722d))
* allow all conventional commit types ([#26](https://github.com/lakekeeper/go-lakekeeper/issues/26)) ([1071522](https://github.com/lakekeeper/go-lakekeeper/commit/10715220244958ca9bae62053c5bf9cd7c96badf))
* always fully rebuild the graphify graph ([#106](https://github.com/lakekeeper/go-lakekeeper/issues/106)) ([2a69eb9](https://github.com/lakekeeper/go-lakekeeper/commit/2a69eb957e53b40b10fcff10ae203d2c50f56235))
* **claude:** allow --force-with-lease pushes to development branches ([#159](https://github.com/lakekeeper/go-lakekeeper/issues/159)) ([8c0fa36](https://github.com/lakekeeper/go-lakekeeper/commit/8c0fa36cd8f43bb9b22b5c9149381d9dded2e6dd))
* **deps:** bump brotli and klauspost/compress for govulncheck ([#43](https://github.com/lakekeeper/go-lakekeeper/issues/43)) ([f521028](https://github.com/lakekeeper/go-lakekeeper/commit/f52102827d2c36e9759583111758cde213843273))
* **deps:** update actions/setup-go action to v7.1.0 ([#110](https://github.com/lakekeeper/go-lakekeeper/issues/110)) ([83955af](https://github.com/lakekeeper/go-lakekeeper/commit/83955af2737dd36f4e8eaadc3052e58b87c4278a))
* **deps:** update alpine docker tag to v3.24 ([#31](https://github.com/lakekeeper/go-lakekeeper/issues/31)) ([9d9f29b](https://github.com/lakekeeper/go-lakekeeper/commit/9d9f29ba8c509eff0d90a72100bf4df8bf70b8ef))
* **deps:** update alpine docker tag to v3.25 ([#132](https://github.com/lakekeeper/go-lakekeeper/issues/132)) ([0d9c4d2](https://github.com/lakekeeper/go-lakekeeper/commit/0d9c4d2ed50d95711f4c88474984b2df4910334b))
* **deps:** update azure/setup-helm action to v5.1.0 ([#94](https://github.com/lakekeeper/go-lakekeeper/issues/94)) ([b45c39c](https://github.com/lakekeeper/go-lakekeeper/commit/b45c39cb94b9d1d1820739b2b420533ea6460655))
* **deps:** update dependency goreleaser/goreleaser to v2.20.0 ([#32](https://github.com/lakekeeper/go-lakekeeper/issues/32)) ([7fe936d](https://github.com/lakekeeper/go-lakekeeper/commit/7fe936d13b207cb880bac74a5b024826ba702484))
* **deps:** update dependency goreleaser/goreleaser to v2.20.1 ([#70](https://github.com/lakekeeper/go-lakekeeper/issues/70)) ([c8e8148](https://github.com/lakekeeper/go-lakekeeper/commit/c8e81480d6e820f177053fb434431ec277e0d882))
* **deps:** update dependency goreleaser/goreleaser to v2.20.2 ([#88](https://github.com/lakekeeper/go-lakekeeper/issues/88)) ([c763c60](https://github.com/lakekeeper/go-lakekeeper/commit/c763c6088a2ceeb3198a6e08e592758145e17a9a))
* **deps:** update dependency goreleaser/goreleaser to v2.20.3 ([#104](https://github.com/lakekeeper/go-lakekeeper/issues/104)) ([42882fa](https://github.com/lakekeeper/go-lakekeeper/commit/42882fa5797d26526217c5858b38f21d4761014a))
* **deps:** update dependency goreleaser/goreleaser to v2.20.4 ([#131](https://github.com/lakekeeper/go-lakekeeper/issues/131)) ([ac19712](https://github.com/lakekeeper/go-lakekeeper/commit/ac197126efbfd0ae7ab69629fa4f08e7a80933e8))
* **deps:** update dependency goreleaser/goreleaser to v2.20.5 ([#134](https://github.com/lakekeeper/go-lakekeeper/issues/134)) ([f247d94](https://github.com/lakekeeper/go-lakekeeper/commit/f247d94f060a08672bae1128c5a85f30b38fd557))
* **deps:** update dependency goreleaser/goreleaser to v2.20.6 ([#151](https://github.com/lakekeeper/go-lakekeeper/issues/151)) ([54b2bed](https://github.com/lakekeeper/go-lakekeeper/commit/54b2bed24c8638f89c3a825604230ed3cf91ae2f))
* **deps:** update dependency goreleaser/goreleaser to v2.20.7 ([#169](https://github.com/lakekeeper/go-lakekeeper/issues/169)) ([df393e7](https://github.com/lakekeeper/go-lakekeeper/commit/df393e7a61971db93164e66049f664b05ad87f50))
* **deps:** update dependency graphifyy to v0.9.103 ([#33](https://github.com/lakekeeper/go-lakekeeper/issues/33)) ([7b262a3](https://github.com/lakekeeper/go-lakekeeper/commit/7b262a398c2f5b43c86f8863e4ec6b11372fb7fa))
* **deps:** update dependency graphifyy to v0.9.104 ([#51](https://github.com/lakekeeper/go-lakekeeper/issues/51)) ([9d519aa](https://github.com/lakekeeper/go-lakekeeper/commit/9d519aaed2f2277acc3fe19ba7249386acd46f97))
* **deps:** update dependency graphifyy to v0.9.105 ([#62](https://github.com/lakekeeper/go-lakekeeper/issues/62)) ([67608ec](https://github.com/lakekeeper/go-lakekeeper/commit/67608ecf01d917d4c0b014a00b425a7941b508c7))
* **deps:** update dependency graphifyy to v0.9.106 ([#68](https://github.com/lakekeeper/go-lakekeeper/issues/68)) ([bac5f6d](https://github.com/lakekeeper/go-lakekeeper/commit/bac5f6de830840817acf868529e921ed1b4d9b38))
* **deps:** update dependency graphifyy to v0.9.107 ([#86](https://github.com/lakekeeper/go-lakekeeper/issues/86)) ([123525e](https://github.com/lakekeeper/go-lakekeeper/commit/123525e9c291b03c0d3289e86f301428f3ba3646))
* **deps:** update dependency graphifyy to v0.9.108 ([#89](https://github.com/lakekeeper/go-lakekeeper/issues/89)) ([8d33257](https://github.com/lakekeeper/go-lakekeeper/commit/8d332578bd819e80fe0bf6193130d508b908f58f))
* **deps:** update dependency graphifyy to v0.9.109 ([#92](https://github.com/lakekeeper/go-lakekeeper/issues/92)) ([c481754](https://github.com/lakekeeper/go-lakekeeper/commit/c481754b3f00c52e8340a7eb263fd90664e10b45))
* **deps:** update dependency graphifyy to v0.9.111 ([#93](https://github.com/lakekeeper/go-lakekeeper/issues/93)) ([d08a4e8](https://github.com/lakekeeper/go-lakekeeper/commit/d08a4e8b5eef8dc3484947988a06dad38550fd4d))
* **deps:** update dependency graphifyy to v0.9.112 ([#99](https://github.com/lakekeeper/go-lakekeeper/issues/99)) ([9ce59af](https://github.com/lakekeeper/go-lakekeeper/commit/9ce59af8971b4dff7e3342fbce091f9bffa448ce))
* **deps:** update dependency graphifyy to v0.9.113 ([#102](https://github.com/lakekeeper/go-lakekeeper/issues/102)) ([ed4140a](https://github.com/lakekeeper/go-lakekeeper/commit/ed4140ab09bc83a00b832ae8b57dafc5d0735b27))
* **deps:** update dependency graphifyy to v0.9.114 ([#107](https://github.com/lakekeeper/go-lakekeeper/issues/107)) ([dcf8d32](https://github.com/lakekeeper/go-lakekeeper/commit/dcf8d32e781fc47a91163d717be29ee43af05200))
* **deps:** update dependency graphifyy to v0.9.115 ([#109](https://github.com/lakekeeper/go-lakekeeper/issues/109)) ([e35e7b5](https://github.com/lakekeeper/go-lakekeeper/commit/e35e7b5097f4b73e21b3471a1339ce2363766e0a))
* **deps:** update dependency graphifyy to v0.9.118 ([#111](https://github.com/lakekeeper/go-lakekeeper/issues/111)) ([655f4a3](https://github.com/lakekeeper/go-lakekeeper/commit/655f4a3a75786f94216c2237abb4b7d771c97803))
* **deps:** update dependency graphifyy to v0.9.119 ([#112](https://github.com/lakekeeper/go-lakekeeper/issues/112)) ([8967759](https://github.com/lakekeeper/go-lakekeeper/commit/896775977682f5bfc27c4e94e9f75ca3086f980a))
* **deps:** update dependency graphifyy to v0.9.120 ([#114](https://github.com/lakekeeper/go-lakekeeper/issues/114)) ([7bc94e6](https://github.com/lakekeeper/go-lakekeeper/commit/7bc94e6a9222689bdee03a6da48e8e06d386b483))
* **deps:** update dependency graphifyy to v0.9.121 ([#116](https://github.com/lakekeeper/go-lakekeeper/issues/116)) ([36da58b](https://github.com/lakekeeper/go-lakekeeper/commit/36da58b8245e23c81b4f3ba9c4a4f8396cf97e11))
* **deps:** update dependency graphifyy to v0.9.122 ([#118](https://github.com/lakekeeper/go-lakekeeper/issues/118)) ([2ee3f9d](https://github.com/lakekeeper/go-lakekeeper/commit/2ee3f9d831e72e4b1e7200f3c4580020d8b0184a))
* **deps:** update dependency graphifyy to v0.9.123 ([#119](https://github.com/lakekeeper/go-lakekeeper/issues/119)) ([717d179](https://github.com/lakekeeper/go-lakekeeper/commit/717d179d0e9df79fefa3a6e856a5413fee2cf814))
* **deps:** update dependency graphifyy to v0.9.124 ([#120](https://github.com/lakekeeper/go-lakekeeper/issues/120)) ([dd244eb](https://github.com/lakekeeper/go-lakekeeper/commit/dd244eb543fe4d5fc56d63b4e2d74acda0acf3de))
* **deps:** update dependency graphifyy to v0.9.125 ([#130](https://github.com/lakekeeper/go-lakekeeper/issues/130)) ([a9c6a69](https://github.com/lakekeeper/go-lakekeeper/commit/a9c6a69066ea2846670149aa351bd4c859e6f688))
* **deps:** update dependency graphifyy to v0.9.127 ([#133](https://github.com/lakekeeper/go-lakekeeper/issues/133)) ([86e50ef](https://github.com/lakekeeper/go-lakekeeper/commit/86e50ef8f274ebe55943a129f2df1b2d867ff5f8))
* **deps:** update dependency graphifyy to v0.9.128 ([#140](https://github.com/lakekeeper/go-lakekeeper/issues/140)) ([ccc7047](https://github.com/lakekeeper/go-lakekeeper/commit/ccc70479629cf014f40566c9cb92086dd10b029e))
* **deps:** update dependency graphifyy to v0.9.129 ([#148](https://github.com/lakekeeper/go-lakekeeper/issues/148)) ([7c8591b](https://github.com/lakekeeper/go-lakekeeper/commit/7c8591bd048821ffa48f5d98e1939fd00207dd5e))
* **deps:** update dependency graphifyy to v0.9.130 ([#154](https://github.com/lakekeeper/go-lakekeeper/issues/154)) ([c3240b5](https://github.com/lakekeeper/go-lakekeeper/commit/c3240b59a3c469e857c6166076ada3c0f0499ca1))
* **deps:** update dependency graphifyy to v0.9.131 ([#165](https://github.com/lakekeeper/go-lakekeeper/issues/165)) ([73fb18e](https://github.com/lakekeeper/go-lakekeeper/commit/73fb18e76765a9326094ba265038850ad9f23aa5))
* **deps:** update dependency graphifyy to v0.9.132 ([#166](https://github.com/lakekeeper/go-lakekeeper/issues/166)) ([9f2df6a](https://github.com/lakekeeper/go-lakekeeper/commit/9f2df6a7b8bb0e84de542eec69d9855b800ca8ef))
* **deps:** update dependency graphifyy to v0.9.133 ([#171](https://github.com/lakekeeper/go-lakekeeper/issues/171)) ([3e8441a](https://github.com/lakekeeper/go-lakekeeper/commit/3e8441ac49378071058216f6f5653f0801a70315))
* **deps:** update dependency helm to v4.3.3 ([#135](https://github.com/lakekeeper/go-lakekeeper/issues/135)) ([3c09b5a](https://github.com/lakekeeper/go-lakekeeper/commit/3c09b5a354f1a03b6356bfe45c019d993b2908b2))
* **deps:** update dependency helm/helm to v4.3.2 ([#90](https://github.com/lakekeeper/go-lakekeeper/issues/90)) ([fc53d66](https://github.com/lakekeeper/go-lakekeeper/commit/fc53d665b8ad6872e7fbd63e65adda855adb0ca1))
* **deps:** update dependency helm/helm to v4.3.3 ([#136](https://github.com/lakekeeper/go-lakekeeper/issues/136)) ([d0dbd49](https://github.com/lakekeeper/go-lakekeeper/commit/d0dbd4940a94876ea7fd607e05929c3c2788e47e))
* **deps:** update docker/login-action action to v4.8.0 ([#49](https://github.com/lakekeeper/go-lakekeeper/issues/49)) ([dac128c](https://github.com/lakekeeper/go-lakekeeper/commit/dac128c5cec7e9d1bc0ddbe662b4871c3bbe9fa9))
* **deps:** update github-actions (major) ([#50](https://github.com/lakekeeper/go-lakekeeper/issues/50)) ([f84d78d](https://github.com/lakekeeper/go-lakekeeper/commit/f84d78d66456ff118a175d01fe9a667ef35ff750))
* **deps:** update go toolchain directive to v1.27.4 ([#69](https://github.com/lakekeeper/go-lakekeeper/issues/69)) ([fa3c588](https://github.com/lakekeeper/go-lakekeeper/commit/fa3c5884aa8c48aa21a3ce821fb551392782afc7))
* **deps:** update go toolchain directive to v1.27.5 ([#146](https://github.com/lakekeeper/go-lakekeeper/issues/146)) ([69c11a6](https://github.com/lakekeeper/go-lakekeeper/commit/69c11a63d7ef693d93f0a67a07203f4d561b3b46))
* **deps:** update go-version ([#34](https://github.com/lakekeeper/go-lakekeeper/issues/34)) ([5ab367c](https://github.com/lakekeeper/go-lakekeeper/commit/5ab367c94e7b3f9cf77268fb1faf362c04f80d05))
* **deps:** update googleapis/release-please-action action to v5.0.2 ([#155](https://github.com/lakekeeper/go-lakekeeper/issues/155)) ([3279e23](https://github.com/lakekeeper/go-lakekeeper/commit/3279e23aaabbcaecf32a0d8694fbc4c9ec8ab4b9))
* **deps:** update googleapis/release-please-action action to v5.0.4 ([#167](https://github.com/lakekeeper/go-lakekeeper/issues/167)) ([847810f](https://github.com/lakekeeper/go-lakekeeper/commit/847810fcf205261be3f83040eb70e106461c9d9c))
* **deps:** update helm release lakekeeper to v0.15.0 ([#101](https://github.com/lakekeeper/go-lakekeeper/issues/101)) ([e15371b](https://github.com/lakekeeper/go-lakekeeper/commit/e15371bce6ed26ac03c52c0b75d8b831b25a629a))
* **deps:** update helm release lakekeeper to v0.16.0 ([#147](https://github.com/lakekeeper/go-lakekeeper/issues/147)) ([6666597](https://github.com/lakekeeper/go-lakekeeper/commit/6666597f642b68e14af5cffcb521ff33e4cb41b7))
* **deps:** update helm/kind-action action to v1.15.2 ([#48](https://github.com/lakekeeper/go-lakekeeper/issues/48)) ([04c7cdf](https://github.com/lakekeeper/go-lakekeeper/commit/04c7cdf93a2c84afe09767feeaa146039ebf4366))
* **deps:** update kindest/node docker tag to v1.31.14 ([#28](https://github.com/lakekeeper/go-lakekeeper/issues/28)) ([62d95a7](https://github.com/lakekeeper/go-lakekeeper/commit/62d95a723513c64bc14a77883b7ed13de3583a9c))
* **deps:** update kindest/node docker tag to v1.37.0 ([#36](https://github.com/lakekeeper/go-lakekeeper/issues/36)) ([4f0572e](https://github.com/lakekeeper/go-lakekeeper/commit/4f0572e01003d992a00e84ed60d63d73017a1318))
* **deps:** update module github.com/golangci/golangci-lint/v2 to v2.16.0 ([#149](https://github.com/lakekeeper/go-lakekeeper/issues/149)) ([a78fa37](https://github.com/lakekeeper/go-lakekeeper/commit/a78fa3785c1de4ef2ac59bdbd81d25f53a40e5fb))
* **deps:** update module github.com/oasdiff/oasdiff to v1.42.0 ([#137](https://github.com/lakekeeper/go-lakekeeper/issues/137)) ([c0f4ed6](https://github.com/lakekeeper/go-lakekeeper/commit/c0f4ed671df10ffdb52ec0882eab3922f836228c))
* **deps:** update module github.com/oasdiff/oasdiff to v1.43.0 ([#152](https://github.com/lakekeeper/go-lakekeeper/issues/152)) ([0356f14](https://github.com/lakekeeper/go-lakekeeper/commit/0356f14cf3bfe33784b5e368a53d09c514432fff))
* **deps:** update module github.com/oasdiff/oasdiff to v1.44.0 ([#156](https://github.com/lakekeeper/go-lakekeeper/issues/156)) ([d86cc58](https://github.com/lakekeeper/go-lakekeeper/commit/d86cc582757b51bbfcc4130f01ae744c992a433b))
* **deps:** update module github.com/oasdiff/oasdiff to v1.45.0 ([#157](https://github.com/lakekeeper/go-lakekeeper/issues/157)) ([aadfd4c](https://github.com/lakekeeper/go-lakekeeper/commit/aadfd4ca30ea21d3521b5fe283b33b3fb7a5356f))
* **deps:** update module github.com/oasdiff/oasdiff to v1.46.0 ([#164](https://github.com/lakekeeper/go-lakekeeper/issues/164)) ([66a521d](https://github.com/lakekeeper/go-lakekeeper/commit/66a521d4484d616186d0a0688ce9f325b9b3e358))
* **deps:** update module golang.org/x/tools to v0.53.0 ([#100](https://github.com/lakekeeper/go-lakekeeper/issues/100)) ([967075a](https://github.com/lakekeeper/go-lakekeeper/commit/967075a98ac4004005561a68577ad064451e2795))
* **deps:** update openapitools/openapi-generator-cli docker tag to v7.28.0 ([#115](https://github.com/lakekeeper/go-lakekeeper/issues/115)) ([5077bb2](https://github.com/lakekeeper/go-lakekeeper/commit/5077bb29db0495ab2a0df1b03bb6a1f45da77110))
* **deps:** update openfga/openfga docker tag to v1.22 ([#40](https://github.com/lakekeeper/go-lakekeeper/issues/40)) ([bdd462f](https://github.com/lakekeeper/go-lakekeeper/commit/bdd462fc09c1caf9d601fc47b12c4d4b296deb53))
* **deps:** update openfga/openfga docker tag to v1.23 ([#108](https://github.com/lakekeeper/go-lakekeeper/issues/108)) ([c8c2aa0](https://github.com/lakekeeper/go-lakekeeper/commit/c8c2aa0d4a786c7d6aa8046194232f671097837c))
* **deps:** update postgres docker tag to v19 ([#103](https://github.com/lakekeeper/go-lakekeeper/issues/103)) ([77bd625](https://github.com/lakekeeper/go-lakekeeper/commit/77bd625d1f5ebc76761123f029f5f9944c9a32c5))
* **deps:** update quay.io/keycloak/keycloak docker tag to v26.6.4 ([#29](https://github.com/lakekeeper/go-lakekeeper/issues/29)) ([dccdc6a](https://github.com/lakekeeper/go-lakekeeper/commit/dccdc6a336562de6590f542d443616dabe9d11a9))
* **deps:** update quay.io/keycloak/keycloak docker tag to v26.8.2 ([#41](https://github.com/lakekeeper/go-lakekeeper/issues/41)) ([5a1ecdb](https://github.com/lakekeeper/go-lakekeeper/commit/5a1ecdb6cc0b9eac3422782abc42911ef3a5ed59))
* **deps:** update quay.io/keycloak/keycloak docker tag to v26.8.3 ([#160](https://github.com/lakekeeper/go-lakekeeper/issues/160)) ([5176222](https://github.com/lakekeeper/go-lakekeeper/commit/5176222c8ae1bfd75139635211040413c93a1432))
* **deps:** update quay.io/keycloak/keycloak docker tag to v26.8.4 ([#168](https://github.com/lakekeeper/go-lakekeeper/issues/168)) ([7b418c1](https://github.com/lakekeeper/go-lakekeeper/commit/7b418c1ccb9fe3a51d92d3997d0b035a88556861))
* harden CI checks, pin tool versions, gate latest-main image ([#20](https://github.com/lakekeeper/go-lakekeeper/issues/20)) ([98b99dc](https://github.com/lakekeeper/go-lakekeeper/commit/98b99dc919579c5b76a432b97f2cc085612314ec))
* make agent config agent-agnostic, add api-coverage skill, fix flaky timeout test, switch to gomodguard_v2 ([#71](https://github.com/lakekeeper/go-lakekeeper/issues/71)) ([eb3a87a](https://github.com/lakekeeper/go-lakekeeper/commit/eb3a87a37e224f90181162da2f04df3d6d885b81))
* move agent guidance into AGENTS.md and refresh contributor docs ([#19](https://github.com/lakekeeper/go-lakekeeper/issues/19)) ([66fd402](https://github.com/lakekeeper/go-lakekeeper/commit/66fd4024b3efad38576378d91e9c9686295b3c67))
* remove dead config, fix Makefile, align docs ([#21](https://github.com/lakekeeper/go-lakekeeper/issues/21)) ([35eb070](https://github.com/lakekeeper/go-lakekeeper/commit/35eb070bfeb8eca859391917dc62f167b6c32b12))
* **renovate:** Enable go mod tidy ([#47](https://github.com/lakekeeper/go-lakekeeper/issues/47)) ([821d10f](https://github.com/lakekeeper/go-lakekeeper/commit/821d10f809182137ba9be9bbe5052ee5231f22bd))
* **renovate:** group gomod minor and patch version bumps ([#45](https://github.com/lakekeeper/go-lakekeeper/issues/45)) ([fcff111](https://github.com/lakekeeper/go-lakekeeper/commit/fcff11137c2c5245069acf29cb25a3497df36e04))
* run release-please with a GitHub App token instead of a PAT ([#150](https://github.com/lakekeeper/go-lakekeeper/issues/150)) ([6a653cb](https://github.com/lakekeeper/go-lakekeeper/commit/6a653cbf7b65c39bd6e167db2e8b6f44727283fa))
* share the graphify knowledge graph with the team ([#27](https://github.com/lakekeeper/go-lakekeeper/issues/27)) ([1880100](https://github.com/lakekeeper/go-lakekeeper/commit/18801000d774d2bf9380b8adc8186d9643c5b539))

## [0.1.0](https://github.com/lakekeeper/go-lakekeeper/compare/v0.0.23...v0.1.0) (2026-05-12)


### ⚠ BREAKING CHANGES

* replace hand-written Management API with code-generated client
* the Management API client surface is replaced. client.NewClient(...) becomes client.New(...) / client.NewWithAuthSource(...); ProjectV1().Create(...)-style call sites become ProjectAPI.CreateProject(ctx).CreateProjectRequest(req).Execute() and similarly across every resource. pkg/apis/management/v1/storage/{profile,credential} is removed (use pkg/storage); permissionv1 constants are now flat under managementv1; lkctl warehouse delete --force is removed; cmd/lkctl/errors is removed. See PR #7 description for the migration map.

### Features

* **ci:** run the lkctl E2E suite (compose + kind) on every PR and in the nightly job ([2539046](https://github.com/lakekeeper/go-lakekeeper/commit/253904653401eaa14bc3c7db9af67ce446acbc7f))
* **cli:** add --auth-mode access-token and kubernetes-sa, alongside the default oauth2 client-credentials flow ([2539046](https://github.com/lakekeeper/go-lakekeeper/commit/253904653401eaa14bc3c7db9af67ce446acbc7f))
* **client:** mirror the same response-body wrapping in the pkg/client facade ([2539046](https://github.com/lakekeeper/go-lakekeeper/commit/253904653401eaa14bc3c7db9af67ce446acbc7f))
* **cli:** include the server response body (truncated at 1 KiB) in API errors so RFC 7807 problems surface to operators ([2539046](https://github.com/lakekeeper/go-lakekeeper/commit/253904653401eaa14bc3c7db9af67ce446acbc7f))
* **cli:** reintroduce lkctl commands (project, role, server, user, warehouse, version, whoami) on the generated client ([2539046](https://github.com/lakekeeper/go-lakekeeper/commit/253904653401eaa14bc3c7db9af67ce446acbc7f))
* **e2e:** add lkctl end-to-end harness covering compose and kind backends, gated by build tag e2e_cli ([2539046](https://github.com/lakekeeper/go-lakekeeper/commit/253904653401eaa14bc3c7db9af67ce446acbc7f))
* **permissions:** extract BuildAssignment / DescribeAssignment helpers shared by lkctl and integration ([2539046](https://github.com/lakekeeper/go-lakekeeper/commit/253904653401eaa14bc3c7db9af67ce446acbc7f))
* replace hand-written Management API with code-generated client ([2539046](https://github.com/lakekeeper/go-lakekeeper/commit/253904653401eaa14bc3c7db9af67ce446acbc7f))
* **storage:** add functional-option builders for S3, GCS, ADLS profiles and eight credential variants ([2539046](https://github.com/lakekeeper/go-lakekeeper/commit/253904653401eaa14bc3c7db9af67ce446acbc7f))


### Bug Fixes

* **cli:** print errors to stderr before exiting non-zero (previously swallowed by SilenceErrors) ([2539046](https://github.com/lakekeeper/go-lakekeeper/commit/253904653401eaa14bc3c7db9af67ce446acbc7f))
* **generate:** force bracket notation on relations[] query parameters so the axum/serde_urlencoded backend accepts them ([2539046](https://github.com/lakekeeper/go-lakekeeper/commit/253904653401eaa14bc3c7db9af67ce446acbc7f))
* **openapi:** extend preprocessor to also fix all seven *Assignment schemas via hierarchical-expansion fallback ([2539046](https://github.com/lakekeeper/go-lakekeeper/commit/253904653401eaa14bc3c7db9af67ce446acbc7f))
* **openapi:** preprocess spec to fix StorageCredential round-trip (single-tier oneOf + discriminator, eight clean leaf types) ([2539046](https://github.com/lakekeeper/go-lakekeeper/commit/253904653401eaa14bc3c7db9af67ce446acbc7f))
* **openapi:** tolerate Lakekeeper v0.10.4 servers that pre-date the lakekeeper-version field rename ([2539046](https://github.com/lakekeeper/go-lakekeeper/commit/253904653401eaa14bc3c7db9af67ce446acbc7f))


### Documentation

* add docs/AUTHENTICATION.md and docs/AUTHORIZATION.md covering CLI and SDK flows end-to-end ([2539046](https://github.com/lakekeeper/go-lakekeeper/commit/253904653401eaa14bc3c7db9af67ce446acbc7f))
* add docs/GENERATION.md describing the OpenAPI preprocessor + generator pipeline ([2539046](https://github.com/lakekeeper/go-lakekeeper/commit/253904653401eaa14bc3c7db9af67ce446acbc7f))
* **readme:** add a Lakekeeper compatibility matrix; v0.12.0 is the minimum for client 0.1.x ([2539046](https://github.com/lakekeeper/go-lakekeeper/commit/253904653401eaa14bc3c7db9af67ce446acbc7f))
* rewrite ARCHITECTURE.md and PACKAGES.md around the AuthRoundTripper / generated APIClient ([2539046](https://github.com/lakekeeper/go-lakekeeper/commit/253904653401eaa14bc3c7db9af67ce446acbc7f))


### Miscellaneous Chores

* add Discipline section to CLAUDE.md naming key skills ([#5](https://github.com/lakekeeper/go-lakekeeper/issues/5)) ([72106a8](https://github.com/lakekeeper/go-lakekeeper/commit/72106a8fd8cb64f9cdf8e49ffc15679c71ddd77a))

## [0.0.23](https://github.com/lakekeeper/go-lakekeeper/releases/tag/v0.0.23) (2026-04-29)

Initial release on the `lakekeeper/go-lakekeeper` repository following migration from `baptistegh/go-lakekeeper`. No source-level changes versus the prior `v0.0.23` release on the source repo — the version is held to preserve SemVer continuity. See entries below for the full release history under `baptistegh/go-lakekeeper`.

## [0.0.23](https://github.com/baptistegh/go-lakekeeper/compare/v0.0.22...v0.0.23) (2026-04-12)


### Features

* **project:** add GetAllowedActions ([#216](https://github.com/baptistegh/go-lakekeeper/issues/216)) ([9a08270](https://github.com/baptistegh/go-lakekeeper/commit/9a08270f345abc2a5e881dad91a53b870d05a51e))
* **role:** add new get allowed authorizer actions ([#200](https://github.com/baptistegh/go-lakekeeper/issues/200)) ([fbcb6df](https://github.com/baptistegh/go-lakekeeper/commit/fbcb6df42b9b9340a063cd5b48df676dc6525a92))
* **server:** add GetAllowedActions ([#215](https://github.com/baptistegh/go-lakekeeper/issues/215)) ([0db6ed5](https://github.com/baptistegh/go-lakekeeper/commit/0db6ed5987f9538890431a5db924e013eb406757))
* **server:** add new get allowed authorizer actions ([#197](https://github.com/baptistegh/go-lakekeeper/issues/197)) ([09beac7](https://github.com/baptistegh/go-lakekeeper/commit/09beac7778cda490720ff053079f533aaa8e7f79))
* use debian trixie in container ([#194](https://github.com/baptistegh/go-lakekeeper/issues/194)) ([c6d7e8f](https://github.com/baptistegh/go-lakekeeper/commit/c6d7e8f5e37ad06e2dcc066e8968d49da9d3739f))
* **warehouse:** add new permission methods - mark `GetAccess` as deprecated ([#195](https://github.com/baptistegh/go-lakekeeper/issues/195)) ([98491bd](https://github.com/baptistegh/go-lakekeeper/commit/98491bdda47f29cba48c5ef662e284d3884a3987))


### Bug Fixes

* **deps:** update module github.com/apache/iceberg-go to v0.5.0 ([#238](https://github.com/baptistegh/go-lakekeeper/issues/238)) ([423f34e](https://github.com/baptistegh/go-lakekeeper/commit/423f34e9b4d0a2c708a25dec7f75ab8ee0634107))
* **deps:** update module github.com/google/go-querystring to v1.2.0 ([#219](https://github.com/baptistegh/go-lakekeeper/issues/219)) ([bf5b076](https://github.com/baptistegh/go-lakekeeper/commit/bf5b0768b8c3c4f2128f3afac98aeec1e3dd4e3d))
* **deps:** update module github.com/sirupsen/logrus to v1.9.4 ([#223](https://github.com/baptistegh/go-lakekeeper/issues/223)) ([bbb1bd0](https://github.com/baptistegh/go-lakekeeper/commit/bbb1bd07c1af4c178a809c667e48eaa33bd354ee))
* **deps:** update module github.com/spf13/cobra to v1.10.2 ([#214](https://github.com/baptistegh/go-lakekeeper/issues/214)) ([d0dd036](https://github.com/baptistegh/go-lakekeeper/commit/d0dd0364bda2545795657a27a10de2245af46bd8))
* **deps:** update module golang.org/x/oauth2 to v0.34.0 ([#218](https://github.com/baptistegh/go-lakekeeper/issues/218)) ([38dbde9](https://github.com/baptistegh/go-lakekeeper/commit/38dbde93e8b203f79a778ebc7019615047572306))
* **deps:** update module golang.org/x/oauth2 to v0.35.0 ([#226](https://github.com/baptistegh/go-lakekeeper/issues/226)) ([cc5e24a](https://github.com/baptistegh/go-lakekeeper/commit/cc5e24af1d3cee54a97cbb2da0d1dd3616f10a78))
* **deps:** update module golang.org/x/oauth2 to v0.36.0 ([#241](https://github.com/baptistegh/go-lakekeeper/issues/241)) ([7b93a16](https://github.com/baptistegh/go-lakekeeper/commit/7b93a16d2318391e7c5cb11d04b8d49cd320ae60))


### Miscellaneous Chores

* **deps:** bump go.opentelemetry.io/otel/sdk ([#233](https://github.com/baptistegh/go-lakekeeper/issues/233)) ([be7de33](https://github.com/baptistegh/go-lakekeeper/commit/be7de33f2ea86d95822f9aa6beefa8b97d526ce3))
* **deps:** bump google.golang.org/grpc ([#244](https://github.com/baptistegh/go-lakekeeper/issues/244)) ([6c6f6d2](https://github.com/baptistegh/go-lakekeeper/commit/6c6f6d250cdc166ae56833e58a04ea7c7b7fa4dd))
* **deps:** update actions/checkout action to v6.0.1 ([#211](https://github.com/baptistegh/go-lakekeeper/issues/211)) ([559b8ae](https://github.com/baptistegh/go-lakekeeper/commit/559b8ae4b92f621d63439bf087dc5ce9fa7ae10d))
* **deps:** update actions/checkout action to v6.0.2 ([#225](https://github.com/baptistegh/go-lakekeeper/issues/225)) ([806e586](https://github.com/baptistegh/go-lakekeeper/commit/806e5862cff84a03fb1d55b1a1908fd9b8e90908))
* **deps:** update actions/setup-go action to v6.2.0 ([#222](https://github.com/baptistegh/go-lakekeeper/issues/222)) ([69b5477](https://github.com/baptistegh/go-lakekeeper/commit/69b547754a4efb07a1886743e9852ec60e3bada2))
* **deps:** update actions/setup-go action to v6.3.0 ([#232](https://github.com/baptistegh/go-lakekeeper/issues/232)) ([af882d1](https://github.com/baptistegh/go-lakekeeper/commit/af882d1c4c38767a6ad805feb32c2eadef438007))
* **deps:** update actions/setup-go action to v6.4.0 ([#249](https://github.com/baptistegh/go-lakekeeper/issues/249)) ([2091be4](https://github.com/baptistegh/go-lakekeeper/commit/2091be4a61c88150518670b570e47cc36817a7aa))
* **deps:** update codecov/codecov-action action to v6 ([#248](https://github.com/baptistegh/go-lakekeeper/issues/248)) ([642ab08](https://github.com/baptistegh/go-lakekeeper/commit/642ab08c914f086ab4d3f43cce904514ad921ac1))
* **deps:** update crazy-max/ghaction-import-gpg action to v7 ([#234](https://github.com/baptistegh/go-lakekeeper/issues/234)) ([e6b3323](https://github.com/baptistegh/go-lakekeeper/commit/e6b3323feeab62834c0421b7e4f2baaf378596f1))
* **deps:** update dependency go to v1.25.5 ([#210](https://github.com/baptistegh/go-lakekeeper/issues/210)) ([555bc20](https://github.com/baptistegh/go-lakekeeper/commit/555bc203266fa758bdc859830cccc3bef5bee46f))
* **deps:** update dependency go to v1.25.7 ([#224](https://github.com/baptistegh/go-lakekeeper/issues/224)) ([82eb60f](https://github.com/baptistegh/go-lakekeeper/commit/82eb60fc835b6f29bbd4b710c18fa7aa5c34c86b))
* **deps:** update dependency go to v1.26.2 ([#250](https://github.com/baptistegh/go-lakekeeper/issues/250)) ([c01f396](https://github.com/baptistegh/go-lakekeeper/commit/c01f396ea2bf96493f451709a3e4f891fab3f906))
* **deps:** update docker/build-push-action action to v7 ([#239](https://github.com/baptistegh/go-lakekeeper/issues/239)) ([a925732](https://github.com/baptistegh/go-lakekeeper/commit/a9257320595b532207f6dedb0759e0405715efdd))
* **deps:** update docker/login-action action to v4 ([#235](https://github.com/baptistegh/go-lakekeeper/issues/235)) ([67fc176](https://github.com/baptistegh/go-lakekeeper/commit/67fc176ea975be8cc816e00078e8eda8a4281f3f))
* **deps:** update docker/setup-buildx-action action to v4 ([#237](https://github.com/baptistegh/go-lakekeeper/issues/237)) ([d9eaeb2](https://github.com/baptistegh/go-lakekeeper/commit/d9eaeb20f941b073428ff73af3e53c69fbc06a53))
* **deps:** update docker/setup-qemu-action action to v4 ([#236](https://github.com/baptistegh/go-lakekeeper/issues/236)) ([185328c](https://github.com/baptistegh/go-lakekeeper/commit/185328c2fe0c6a46d5684c13a31d17fa48ba61ad))
* **deps:** update go-version ([#228](https://github.com/baptistegh/go-lakekeeper/issues/228)) ([b54bc31](https://github.com/baptistegh/go-lakekeeper/commit/b54bc312b1080eea81d7f5c4580ba35b5e7a4250))
* **deps:** update golangci/golangci-lint-action action to v9.2.0 ([#212](https://github.com/baptistegh/go-lakekeeper/issues/212)) ([50b283d](https://github.com/baptistegh/go-lakekeeper/commit/50b283d2189e4bc82c8527bfda4c5264b975dfb9))
* **deps:** update goreleaser/goreleaser-action action to v7 ([#231](https://github.com/baptistegh/go-lakekeeper/issues/231)) ([cea131f](https://github.com/baptistegh/go-lakekeeper/commit/cea131fd148db728dc858e6c56ec61e89c1f1eb9))
* **deps:** update marocchino/sticky-pull-request-comment action to v3 ([#242](https://github.com/baptistegh/go-lakekeeper/issues/242)) ([d430dfd](https://github.com/baptistegh/go-lakekeeper/commit/d430dfd523333fb418ea9c661af0150b39b1dea2))
* **deps:** update module github.com/golangci/golangci-lint/v2 to v2.10.1 ([#229](https://github.com/baptistegh/go-lakekeeper/issues/229)) ([4c12c93](https://github.com/baptistegh/go-lakekeeper/commit/4c12c936e3594cdda20039ff6b48000a749cb2bd))
* **deps:** update module github.com/golangci/golangci-lint/v2 to v2.11.3 ([#240](https://github.com/baptistegh/go-lakekeeper/issues/240)) ([3776d19](https://github.com/baptistegh/go-lakekeeper/commit/3776d19f833f908e0b87aaa3e2421aff9980b3cf))
* **deps:** update module github.com/golangci/golangci-lint/v2 to v2.11.4 ([#246](https://github.com/baptistegh/go-lakekeeper/issues/246)) ([d253c6b](https://github.com/baptistegh/go-lakekeeper/commit/d253c6b142e2cbc3396beb4853c3af9e8c5d369b))
* **deps:** update module github.com/golangci/golangci-lint/v2 to v2.7.1 ([#213](https://github.com/baptistegh/go-lakekeeper/issues/213)) ([3f660a4](https://github.com/baptistegh/go-lakekeeper/commit/3f660a4ee7d082d0efca2ecec45f961731b1ac17))
* **deps:** update module github.com/golangci/golangci-lint/v2 to v2.7.2 ([#217](https://github.com/baptistegh/go-lakekeeper/issues/217)) ([7395b33](https://github.com/baptistegh/go-lakekeeper/commit/7395b3314dee113c2976fcc9009d36c715f1aba4))
* **deps:** update module github.com/golangci/golangci-lint/v2 to v2.8.0 ([#221](https://github.com/baptistegh/go-lakekeeper/issues/221)) ([8221a3d](https://github.com/baptistegh/go-lakekeeper/commit/8221a3d8c3b94d920ef952f2cd95bb7d7f56f16e))
* **deps:** update openfga/openfga docker tag to v1.12 ([#243](https://github.com/baptistegh/go-lakekeeper/issues/243)) ([10dffd9](https://github.com/baptistegh/go-lakekeeper/commit/10dffd98d15593b7b0c4763999db78096e9e8150))
* **deps:** update openfga/openfga docker tag to v1.14 ([#247](https://github.com/baptistegh/go-lakekeeper/issues/247)) ([d3dd2e6](https://github.com/baptistegh/go-lakekeeper/commit/d3dd2e656b168c703f43752f2b51bf30f544dad0))
* **deps:** update quay.io/keycloak/keycloak docker tag to v26.4.6 ([#188](https://github.com/baptistegh/go-lakekeeper/issues/188)) ([4ba6a08](https://github.com/baptistegh/go-lakekeeper/commit/4ba6a083ee9f0eff60d0210c9968e13864997c20))
* **deps:** update quay.io/keycloak/keycloak docker tag to v26.4.7 ([#209](https://github.com/baptistegh/go-lakekeeper/issues/209)) ([1549c97](https://github.com/baptistegh/go-lakekeeper/commit/1549c9741b9b262dd5583f19c9bfed30bc8e6779))
* **deps:** update quay.io/keycloak/keycloak docker tag to v26.5.2 ([#220](https://github.com/baptistegh/go-lakekeeper/issues/220)) ([e0b5d3f](https://github.com/baptistegh/go-lakekeeper/commit/e0b5d3fc339c594161965b8312c570fd5d89a92e))
* **deps:** update quay.io/keycloak/keycloak docker tag to v26.5.3 ([#227](https://github.com/baptistegh/go-lakekeeper/issues/227)) ([1695331](https://github.com/baptistegh/go-lakekeeper/commit/1695331b0b6ec001ff08545f27876af36aab0dee))
* **deps:** update quay.io/keycloak/keycloak docker tag to v26.5.5 ([#230](https://github.com/baptistegh/go-lakekeeper/issues/230)) ([7ec6307](https://github.com/baptistegh/go-lakekeeper/commit/7ec6307550c0f61d16ebbe6c920eed0155aad9f2))
* **deps:** update quay.io/keycloak/keycloak docker tag to v26.6.0 ([#251](https://github.com/baptistegh/go-lakekeeper/issues/251)) ([eaecd49](https://github.com/baptistegh/go-lakekeeper/commit/eaecd49d58b7cb681b1fbda87cf673121c1285d1))
* do not comment on correct PR title ([#196](https://github.com/baptistegh/go-lakekeeper/issues/196)) ([1df4597](https://github.com/baptistegh/go-lakekeeper/commit/1df45978ea9ebf7a6db08a237a8822793531fced))
* remove license headers ([#193](https://github.com/baptistegh/go-lakekeeper/issues/193)) ([59fbb2f](https://github.com/baptistegh/go-lakekeeper/commit/59fbb2f15fb9acf66b3f1c4a48a5bd320a55336a))

## [0.0.22](https://github.com/baptistegh/go-lakekeeper/compare/v0.0.21...v0.0.22) (2025-11-25)


### Miscellaneous Chores

* **ci:** use docker buildx ([935261d](https://github.com/baptistegh/go-lakekeeper/commit/935261d4bc02f8c2842d40fa74db972750095984))

## [0.0.21](https://github.com/baptistegh/go-lakekeeper/compare/v0.0.20...v0.0.21) (2025-11-24)


### Miscellaneous Chores

* fix goreleaser ([#185](https://github.com/baptistegh/go-lakekeeper/issues/185)) ([2511d56](https://github.com/baptistegh/go-lakekeeper/commit/2511d56029e22cd2f5545fd9cab4f40e59f4436c))

## [0.0.20](https://github.com/baptistegh/go-lakekeeper/compare/v0.0.19...v0.0.20) (2025-11-24)


### Features

* add statistics and protection warehouse/project actions ([#162](https://github.com/baptistegh/go-lakekeeper/issues/162)) ([ef5feed](https://github.com/baptistegh/go-lakekeeper/commit/ef5feed1aec6b75d3e640920475ca21f65b40246))
* remove deprecated default-project related endpoints ([#181](https://github.com/baptistegh/go-lakekeeper/issues/181)) ([ca7779c](https://github.com/baptistegh/go-lakekeeper/commit/ca7779c1c64a016ebb86de2eba94a2485a214f94))


### Bug Fixes

* Resolve failing integration tests on permissions ([#182](https://github.com/baptistegh/go-lakekeeper/issues/182)) ([ad8011f](https://github.com/baptistegh/go-lakekeeper/commit/ad8011f86ab35951ef22e0eb331fc69baf4dbc07))


### Miscellaneous Chores

* **ci:** remove daily schedule on renovate config ([#166](https://github.com/baptistegh/go-lakekeeper/issues/166)) ([d37272b](https://github.com/baptistegh/go-lakekeeper/commit/d37272bd322b25ba621e3f4f45ae6540509ebb80))
* **ci:** set up renovate ([#163](https://github.com/baptistegh/go-lakekeeper/issues/163)) ([cf6078c](https://github.com/baptistegh/go-lakekeeper/commit/cf6078c406747b02043a852856b628d895cc3c51))
* **ci:** update goreleaser configuration ([#184](https://github.com/baptistegh/go-lakekeeper/issues/184)) ([d15ee51](https://github.com/baptistegh/go-lakekeeper/commit/d15ee51033332b605ac702f8e8652b32e3d8b596))
* **ci:** use `latest` version of golangci-lint ([#183](https://github.com/baptistegh/go-lakekeeper/issues/183)) ([6a26f9f](https://github.com/baptistegh/go-lakekeeper/commit/6a26f9f837b6a89c2b5c5a122273cfad4a220ed2))
* **config:** migrate Renovate config ([#172](https://github.com/baptistegh/go-lakekeeper/issues/172)) ([7bc83cb](https://github.com/baptistegh/go-lakekeeper/commit/7bc83cb748f334836ebf229b86b2a259791be9a0))
* **deps:** bump github.com/apache/iceberg-go from 0.3.0 to 0.4.0 ([#147](https://github.com/baptistegh/go-lakekeeper/issues/147)) ([98b9ef4](https://github.com/baptistegh/go-lakekeeper/commit/98b9ef453f52fa2c31220f07271b44af110c3488))
* **deps:** bump golang.org/x/crypto from 0.42.0 to 0.45.0 in the go_modules group across 1 directory ([#177](https://github.com/baptistegh/go-lakekeeper/issues/177)) ([495ef25](https://github.com/baptistegh/go-lakekeeper/commit/495ef2580fa6c26755ac6bf049783319eaa36426))
* **deps:** bump golang.org/x/oauth2 from 0.31.0 to 0.32.0 ([#146](https://github.com/baptistegh/go-lakekeeper/issues/146)) ([ece634e](https://github.com/baptistegh/go-lakekeeper/commit/ece634e7559c05e72e277f5d95a69329484b9fa1))
* **deps:** bump golang.org/x/oauth2 from 0.32.0 to 0.33.0 ([#150](https://github.com/baptistegh/go-lakekeeper/issues/150)) ([961f61a](https://github.com/baptistegh/go-lakekeeper/commit/961f61a71164d0777f8418d0aaf721d006de57f1))
* **deps:** bump golangci/golangci-lint-action from 8.0.0 to 9.0.0 in the github-actions group ([#149](https://github.com/baptistegh/go-lakekeeper/issues/149)) ([7ba84a0](https://github.com/baptistegh/go-lakekeeper/commit/7ba84a018920096b792a156e3a6cb8e67fc45db6))
* **deps:** update actions/checkout action to v6 ([#179](https://github.com/baptistegh/go-lakekeeper/issues/179)) ([2cd360c](https://github.com/baptistegh/go-lakekeeper/commit/2cd360ca302d21cf060582caf412d737e88b7c69))
* **deps:** update all non-major dependencies ([df084fc](https://github.com/baptistegh/go-lakekeeper/commit/df084fcba13a369578f7ed4b24b45e49aa93b028))
* **deps:** update all non-major dependencies ([95db8cb](https://github.com/baptistegh/go-lakekeeper/commit/95db8cb086609791a7ba8986e083dceaafcd5d67))
* **deps:** update all non-major dependencies (minor) ([#168](https://github.com/baptistegh/go-lakekeeper/issues/168)) ([df084fc](https://github.com/baptistegh/go-lakekeeper/commit/df084fcba13a369578f7ed4b24b45e49aa93b028))
* **deps:** update all non-major dependencies (minor) ([#178](https://github.com/baptistegh/go-lakekeeper/issues/178)) ([d37e55a](https://github.com/baptistegh/go-lakekeeper/commit/d37e55a78c554e0c717d1e20ece5524ed9f5193c))
* **deps:** update all non-major dependencies (patch) ([#167](https://github.com/baptistegh/go-lakekeeper/issues/167)) ([95db8cb](https://github.com/baptistegh/go-lakekeeper/commit/95db8cb086609791a7ba8986e083dceaafcd5d67))
* **deps:** update dependency mkdocs-material to v9 ([#159](https://github.com/baptistegh/go-lakekeeper/issues/159)) ([64af7d1](https://github.com/baptistegh/go-lakekeeper/commit/64af7d1e07998e84a4a6fc41a456d4383bb5dc95))
* **deps:** update dependency ubuntu to v24 ([#160](https://github.com/baptistegh/go-lakekeeper/issues/160)) ([11ac251](https://github.com/baptistegh/go-lakekeeper/commit/11ac251bb114d26967a1ad729e2e72e993d50f8c))
* **deps:** update go-version ([#175](https://github.com/baptistegh/go-lakekeeper/issues/175)) ([b4d6bb2](https://github.com/baptistegh/go-lakekeeper/commit/b4d6bb25d9f7bb52c22e3184241300dc8d49436e))
* **deps:** update postgres docker tag to v18 ([#161](https://github.com/baptistegh/go-lakekeeper/issues/161)) ([6e3d99e](https://github.com/baptistegh/go-lakekeeper/commit/6e3d99e1b61811f88df2b08e57aa8647c17088c2))
* **renovate:** not grouping go toolchain updates ([#169](https://github.com/baptistegh/go-lakekeeper/issues/169)) ([9414097](https://github.com/baptistegh/go-lakekeeper/commit/941409787329c4904413e28f4de3d9b6fb7017df))
* **renovate:** remove grouping dependencies ([#180](https://github.com/baptistegh/go-lakekeeper/issues/180)) ([6a09a93](https://github.com/baptistegh/go-lakekeeper/commit/6a09a93b8a282c02a17fdb7422615b5d8aefe3b1))
* **renovate:** try gomod grouName ([#173](https://github.com/baptistegh/go-lakekeeper/issues/173)) ([9563c73](https://github.com/baptistegh/go-lakekeeper/commit/9563c733711d8c140b5b96eef66ee207d9c7e32a))
* **renovate:** Update configuration ([#171](https://github.com/baptistegh/go-lakekeeper/issues/171)) ([bcf8dfb](https://github.com/baptistegh/go-lakekeeper/commit/bcf8dfb1aeece94a461a6153a900a340dadac110))

## [0.0.19](https://github.com/baptistegh/go-lakekeeper/compare/v0.0.18...v0.0.19) (2025-10-02)


### Features

* **warehouse:** add new actions `get_all_tasks` and `control_all_tasks` ([#143](https://github.com/baptistegh/go-lakekeeper/issues/143)) ([acab155](https://github.com/baptistegh/go-lakekeeper/commit/acab15570352548da7d033f329b9d762b0a70f7b))


### Miscellaneous Chores

* **ci:** use lakekeeper v0.10.0 ([#144](https://github.com/baptistegh/go-lakekeeper/issues/144)) ([0ae88f2](https://github.com/baptistegh/go-lakekeeper/commit/0ae88f22ba1a8de82d040f2a0205203d4d97f04e))

## [0.0.18](https://github.com/baptistegh/go-lakekeeper/compare/v0.0.17...v0.0.18) (2025-09-18)


### Miscellaneous Chores

* **ci:** remove lock workflow ([#134](https://github.com/baptistegh/go-lakekeeper/issues/134)) ([db69bb1](https://github.com/baptistegh/go-lakekeeper/commit/db69bb1ae160c523e2531db6dd1016b762581a29))
* **deps:** bump actions/checkout from 4 to 5 in the github-actions group ([#132](https://github.com/baptistegh/go-lakekeeper/issues/132)) ([5ec4f2c](https://github.com/baptistegh/go-lakekeeper/commit/5ec4f2c875f8cc4402a68b2ebe7badfc79053299))
* **deps:** bump github.com/go-viper/mapstructure/v2 from 2.3.0 to 2.4.0 in the go_modules group ([#135](https://github.com/baptistegh/go-lakekeeper/issues/135)) ([d0400a9](https://github.com/baptistegh/go-lakekeeper/commit/d0400a9acec2b9ed16d20e3202206aca122a3c7f))
* **deps:** bump github.com/spf13/cobra from 1.9.1 to 1.10.1 ([#138](https://github.com/baptistegh/go-lakekeeper/issues/138)) ([15bcbc3](https://github.com/baptistegh/go-lakekeeper/commit/15bcbc3073a8e4a4b1d3c19d4708154858175b37))
* **deps:** bump github.com/stretchr/testify from 1.10.0 to 1.11.0 ([#136](https://github.com/baptistegh/go-lakekeeper/issues/136)) ([1f94fb8](https://github.com/baptistegh/go-lakekeeper/commit/1f94fb87408ed55c2a9de43222dcfa4835f2e10e))
* **deps:** bump github.com/stretchr/testify from 1.11.0 to 1.11.1 ([#137](https://github.com/baptistegh/go-lakekeeper/issues/137)) ([5f1f15f](https://github.com/baptistegh/go-lakekeeper/commit/5f1f15f747759f3fa3517abfb6c7477e1659165e))
* **deps:** bump golang.org/x/oauth2 from 0.30.0 to 0.31.0 ([#140](https://github.com/baptistegh/go-lakekeeper/issues/140)) ([b991475](https://github.com/baptistegh/go-lakekeeper/commit/b991475e0c318cd7a38123ac23a043ef3a1fbe7e))
* **deps:** bump the github-actions group with 2 updates ([#139](https://github.com/baptistegh/go-lakekeeper/issues/139)) ([099c378](https://github.com/baptistegh/go-lakekeeper/commit/099c378c18cfcc9aac0c07a5a0c668decd542af4))
* remove bitnami postgresql image ([#142](https://github.com/baptistegh/go-lakekeeper/issues/142)) ([dc5881f](https://github.com/baptistegh/go-lakekeeper/commit/dc5881fabd457414a711788efb3f900f50182261))

## [0.0.17](https://github.com/baptistegh/go-lakekeeper/compare/v0.0.16...v0.0.17) (2025-08-05)


### Bug Fixes

* **warehouse:** rename remote signing url styles for s3 storage profile ([#130](https://github.com/baptistegh/go-lakekeeper/issues/130)) ([82f30bf](https://github.com/baptistegh/go-lakekeeper/commit/82f30bf3d10d391dd95d5352d84085ea193a7e96))

## [0.0.16](https://github.com/baptistegh/go-lakekeeper/compare/v0.0.15...v0.0.16) (2025-08-01)


### Bug Fixes

* **cli:** project was not used in role/warehouse commands ([#128](https://github.com/baptistegh/go-lakekeeper/issues/128)) ([6251582](https://github.com/baptistegh/go-lakekeeper/commit/6251582c18402f455aa71ab2f1b31981f1867251))

## [0.0.15](https://github.com/baptistegh/go-lakekeeper/compare/v0.0.14...v0.0.15) (2025-08-01)


### Features

* **cli:** add role assignments add command ([#118](https://github.com/baptistegh/go-lakekeeper/issues/118)) ([ad35389](https://github.com/baptistegh/go-lakekeeper/commit/ad353898461062c947bf30d534fd260169390959))
* **cli:** add server permissions-related commands ([#126](https://github.com/baptistegh/go-lakekeeper/issues/126)) ([dc5adc0](https://github.com/baptistegh/go-lakekeeper/commit/dc5adc03cd374da3571df655175119ce965545d8))
* **cli:** introduction of tab writer ([#124](https://github.com/baptistegh/go-lakekeeper/issues/124)) ([c1eb5ac](https://github.com/baptistegh/go-lakekeeper/commit/c1eb5ac66fd4c9411b59a478c577834d61346322))
* **cli:** rename project asssignments update command to add ([#119](https://github.com/baptistegh/go-lakekeeper/issues/119)) ([91c8d22](https://github.com/baptistegh/go-lakekeeper/commit/91c8d22f11e208281503f9b339e66c329af03566))
* **cli:** warehouse commands add/delete/list ([#121](https://github.com/baptistegh/go-lakekeeper/issues/121)) ([73c5879](https://github.com/baptistegh/go-lakekeeper/commit/73c5879d57c5ae1e265716ef32ab1ef8215d968c))


### Bug Fixes

* **cli:** no authentication on version command ([#113](https://github.com/baptistegh/go-lakekeeper/issues/113)) ([d5687de](https://github.com/baptistegh/go-lakekeeper/commit/d5687de8f48a6bd2941b1ce93a51c0700aaf9fee))


### Documentation

* generate CLI documentation ([#127](https://github.com/baptistegh/go-lakekeeper/issues/127)) ([0610765](https://github.com/baptistegh/go-lakekeeper/commit/0610765ea2b227c4e55b37bda97987c19c47a4b0))


### Miscellaneous Chores

* **ci:** Add PR title checker ([#123](https://github.com/baptistegh/go-lakekeeper/issues/123)) ([8ca0ca9](https://github.com/baptistegh/go-lakekeeper/commit/8ca0ca9636f6cec60bdd7df11d46ca5ab343b0ae))
* **ci:** fix lint CLI add warehouse command ([#122](https://github.com/baptistegh/go-lakekeeper/issues/122)) ([91b7cb9](https://github.com/baptistegh/go-lakekeeper/commit/91b7cb9bf8b54824e372352f17f1d0de053ce0d0))
* **ci:** rename published binaries ([#117](https://github.com/baptistegh/go-lakekeeper/issues/117)) ([a1e5f52](https://github.com/baptistegh/go-lakekeeper/commit/a1e5f52c18dfbcf9546b6145d22db5efce73b560))
* **ci:** set docs label on docs/** change ([#125](https://github.com/baptistegh/go-lakekeeper/issues/125)) ([b06c2a1](https://github.com/baptistegh/go-lakekeeper/commit/b06c2a1180fd29cd80368885d224e4d9113bd78a))
* **docs:** add a table of contents in README.me ([#116](https://github.com/baptistegh/go-lakekeeper/issues/116)) ([486f4c9](https://github.com/baptistegh/go-lakekeeper/commit/486f4c994e24886554a806c030948d7bda908820))
* **docs:** add CLI examples ([#120](https://github.com/baptistegh/go-lakekeeper/issues/120)) ([ed6d451](https://github.com/baptistegh/go-lakekeeper/commit/ed6d45163fb99d167afb552829090e61b5ab405d))
* **docs:** add CLI usage in README.md ([#114](https://github.com/baptistegh/go-lakekeeper/issues/114)) ([6844b14](https://github.com/baptistegh/go-lakekeeper/commit/6844b14cfd06a3c231dcffc24ba81d85dacfde61))
* **docs:** replace nightly badge in README.md ([#112](https://github.com/baptistegh/go-lakekeeper/issues/112)) ([5aed91f](https://github.com/baptistegh/go-lakekeeper/commit/5aed91f451c82acdebb56cff6b6285f2d44cade9))

## [0.0.14](https://github.com/baptistegh/go-lakekeeper/compare/v0.0.13...v0.0.14) (2025-07-30)


### Miscellaneous Chores

* fix goreleaser release repo name ([#110](https://github.com/baptistegh/go-lakekeeper/issues/110)) ([320e29a](https://github.com/baptistegh/go-lakekeeper/commit/320e29ae9a2567ed7e154d67b2852bff47392eef))

## [0.0.13](https://github.com/baptistegh/go-lakekeeper/compare/v0.0.12...v0.0.13) (2025-07-30)


### Miscellaneous Chores

* fix publish container image on release ([#108](https://github.com/baptistegh/go-lakekeeper/issues/108)) ([ace86ef](https://github.com/baptistegh/go-lakekeeper/commit/ace86efdbc04cf5afd5752f036ffb0d6710c3af7))

## [0.0.12](https://github.com/baptistegh/go-lakekeeper/compare/v0.0.11...v0.0.12) (2025-07-30)


### Features

* **cli:** introduction of the command line interface ([#103](https://github.com/baptistegh/go-lakekeeper/issues/103)) ([7133351](https://github.com/baptistegh/go-lakekeeper/commit/7133351991a341a31618d9c5ada998f8a2e410a1))
* **test:** add client options tests ([#99](https://github.com/baptistegh/go-lakekeeper/issues/99)) ([08d7779](https://github.com/baptistegh/go-lakekeeper/commit/08d777929a585641aeb978eddd2b763896af290e))


### Bug Fixes

* **warehouse:** filter by status ([#102](https://github.com/baptistegh/go-lakekeeper/issues/102)) ([a97ff1e](https://github.com/baptistegh/go-lakekeeper/commit/a97ff1e904951b3476d67b78e4724a6dc0cc73bb))


### Miscellaneous Chores

* add status badges in README.md ([#98](https://github.com/baptistegh/go-lakekeeper/issues/98)) ([15b9850](https://github.com/baptistegh/go-lakekeeper/commit/15b98504727ef31025e6b72f20349f53b0d55832))
* **build:** set go version to 1.24 ([#101](https://github.com/baptistegh/go-lakekeeper/issues/101)) ([21cf182](https://github.com/baptistegh/go-lakekeeper/commit/21cf182758e89c93f1873b0e03ca91589a4bd10a))
* **ci:** publish container image on main branch ([#106](https://github.com/baptistegh/go-lakekeeper/issues/106)) ([62e20ff](https://github.com/baptistegh/go-lakekeeper/commit/62e20ffab931d331804f60e3620cd6c9d83b29bc))
* **deps:** bump github.com/go-viper/mapstructure/v2 ([f6a6bc7](https://github.com/baptistegh/go-lakekeeper/commit/f6a6bc7d1ecc51078645ba3312f1d3bf41faace1))
* **deps:** bump github.com/go-viper/mapstructure/v2 from 2.2.1 to 2.3.0 in the go_modules group ([#105](https://github.com/baptistegh/go-lakekeeper/issues/105)) ([f6a6bc7](https://github.com/baptistegh/go-lakekeeper/commit/f6a6bc7d1ecc51078645ba3312f1d3bf41faace1))
* **deps:** bump the github-actions group with 2 updates ([#104](https://github.com/baptistegh/go-lakekeeper/issues/104)) ([914b439](https://github.com/baptistegh/go-lakekeeper/commit/914b4394defa652f3cd31ad331365d5072bb67bd))
* set up release please sections ([#107](https://github.com/baptistegh/go-lakekeeper/issues/107)) ([2c04c77](https://github.com/baptistegh/go-lakekeeper/commit/2c04c778c7b64d675c2349e81732aa0bac33425a))

## [0.0.11](https://github.com/baptistegh/go-lakekeeper/compare/v0.0.10...v0.0.11) (2025-07-21)


### ⚠ BREAKING CHANGES

* add explicit context argument to all API methods ([#92](https://github.com/baptistegh/go-lakekeeper/issues/92))

### Features

* add explicit context argument to all API methods ([#92](https://github.com/baptistegh/go-lakekeeper/issues/92)) ([7eb0818](https://github.com/baptistegh/go-lakekeeper/commit/7eb0818a1b6cfe90a766be3ad842ff8b1d5827a1))
* add integration with go-iceberg for catalog endpoints ([#89](https://github.com/baptistegh/go-lakekeeper/issues/89)) ([553afcb](https://github.com/baptistegh/go-lakekeeper/commit/553afcbfc4b30966ee0f4a5b1dd3be53e96d0ef2))
* **warehouse:** add deprecation notice for GetProtection ([#96](https://github.com/baptistegh/go-lakekeeper/issues/96)) ([df774ba](https://github.com/baptistegh/go-lakekeeper/commit/df774baaac5af01e8514d529523daddb00cd4835))
* **warehouse:** add few missing methods ([#94](https://github.com/baptistegh/go-lakekeeper/issues/94)) ([20e080b](https://github.com/baptistegh/go-lakekeeper/commit/20e080b70cd32600c4744711ce472f89447888c8))
* **warehouse:** add get statistics ([#95](https://github.com/baptistegh/go-lakekeeper/issues/95)) ([cc8ecff](https://github.com/baptistegh/go-lakekeeper/commit/cc8ecffc5a3ba428e8c81a91b1a1678c1aa80be2))
* **warehouse:** add GetNamespaceProtection ([#94](https://github.com/baptistegh/go-lakekeeper/issues/94)) ([20e080b](https://github.com/baptistegh/go-lakekeeper/commit/20e080b70cd32600c4744711ce472f89447888c8))
* **warehouse:** add GetTableProtection method ([#96](https://github.com/baptistegh/go-lakekeeper/issues/96)) ([df774ba](https://github.com/baptistegh/go-lakekeeper/commit/df774baaac5af01e8514d529523daddb00cd4835))
* **warehouse:** add GetViewProtection method ([#96](https://github.com/baptistegh/go-lakekeeper/issues/96)) ([df774ba](https://github.com/baptistegh/go-lakekeeper/commit/df774baaac5af01e8514d529523daddb00cd4835))
* **warehouse:** add ListSoftDeletedTabular ([#94](https://github.com/baptistegh/go-lakekeeper/issues/94)) ([20e080b](https://github.com/baptistegh/go-lakekeeper/commit/20e080b70cd32600c4744711ce472f89447888c8))
* **warehouse:** add SetNamespaceProtection ([#94](https://github.com/baptistegh/go-lakekeeper/issues/94)) ([20e080b](https://github.com/baptistegh/go-lakekeeper/commit/20e080b70cd32600c4744711ce472f89447888c8))
* **warehouse:** add SetTableProtection method ([#96](https://github.com/baptistegh/go-lakekeeper/issues/96)) ([df774ba](https://github.com/baptistegh/go-lakekeeper/commit/df774baaac5af01e8514d529523daddb00cd4835))
* **warehouse:** add SetViewProtection method ([#96](https://github.com/baptistegh/go-lakekeeper/issues/96)) ([df774ba](https://github.com/baptistegh/go-lakekeeper/commit/df774baaac5af01e8514d529523daddb00cd4835))
* **warehouse:** add table and view protection methods ([#96](https://github.com/baptistegh/go-lakekeeper/issues/96)) ([df774ba](https://github.com/baptistegh/go-lakekeeper/commit/df774baaac5af01e8514d529523daddb00cd4835))
* **warehouse:** add UndropTabular ([#94](https://github.com/baptistegh/go-lakekeeper/issues/94)) ([20e080b](https://github.com/baptistegh/go-lakekeeper/commit/20e080b70cd32600c4744711ce472f89447888c8))


### Miscellaneous Chores

* prepare release 0.0.11 ([afa161a](https://github.com/baptistegh/go-lakekeeper/commit/afa161a43e419f61143ef8c5e92c46035ae5d437))

## 0.0.10 (2025-07-19)

<!-- Release notes generated using configuration in .github/release.yml at main -->

## What's Changed
### 🎉 Features
* feat(permission): remove project scope on warehouse by @baptistegh in https://github.com/baptistegh/go-lakekeeper/pull/87


**Full Changelog**: https://github.com/baptistegh/go-lakekeeper/compare/v0.0.9...v0.0.10

## 0.0.9 (2025-07-18)

<!-- Release notes generated using configuration in .github/release.yml at main -->

## What's Changed
### 🎉 Features
* feat: add control on bootstrap user role by @baptistegh in https://github.com/baptistegh/go-lakekeeper/pull/82
* feat(permission): add warehouse interfaces by @baptistegh in https://github.com/baptistegh/go-lakekeeper/pull/85
* feat(permission): add missing GetAccess on role by @baptistegh in https://github.com/baptistegh/go-lakekeeper/pull/86
### Other Changes
* chore(ci): add v0.9.3 support by @baptistegh in https://github.com/baptistegh/go-lakekeeper/pull/80


**Full Changelog**: https://github.com/baptistegh/go-lakekeeper/compare/v0.0.8...v0.0.9

## 0.0.8 (2025-07-17)

<!-- Release notes generated using configuration in .github/release.yml at main -->

## What's Changed
### 🎉 Features
* feat(permission): add role interfaces by @baptistegh in https://github.com/baptistegh/go-lakekeeper/pull/78


**Full Changelog**: https://github.com/baptistegh/go-lakekeeper/compare/v0.0.7...v0.0.8

## 0.0.7 (2025-07-16)

<!-- Release notes generated using configuration in .github/release.yml at main -->

## What's Changed
### 🎉 Features
* feat(permission): implement server permissions interfaces by @baptistegh in https://github.com/baptistegh/go-lakekeeper/pull/52
* feat(permissions): add filtering support to server get access endpoint by @baptistegh in https://github.com/baptistegh/go-lakekeeper/pull/69
* feat(permission): add project interface support by @baptistegh in https://github.com/baptistegh/go-lakekeeper/pull/75
* feat(project): add get api statistics endpoint support by @baptistegh in https://github.com/baptistegh/go-lakekeeper/pull/70
### ✅ Bug Fixes
* fix(permission): rename all project related objects in server by @baptistegh in https://github.com/baptistegh/go-lakekeeper/pull/74
### 📚 Documentation
* chore: clean CHANGELOG.md by @baptistegh in https://github.com/baptistegh/go-lakekeeper/pull/50
### Other Changes
* chore: DRY in integration tests by @baptistegh in https://github.com/baptistegh/go-lakekeeper/pull/76


**Full Changelog**: https://github.com/baptistegh/go-lakekeeper/compare/v0.0.6...v0.0.7

## 0.0.6 (2025-07-15)

<!-- Release notes generated using configuration in .github/release.yml at main -->

## What's Changed
### Other Changes
* chore(release-please): fix previous tag by @baptistegh in https://github.com/baptistegh/go-lakekeeper/pull/46
* chore(release-please): rework v0.0.0 by @baptistegh in https://github.com/baptistegh/go-lakekeeper/pull/48


**Full Changelog**: https://github.com/baptistegh/go-lakekeeper/commits/v0.0.6
