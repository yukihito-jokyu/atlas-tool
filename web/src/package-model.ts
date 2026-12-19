import type { PackagesResponse } from "./api-types";

export type Package = NonNullable<PackagesResponse["packages"]>[number];

// テストのファイルだけのパッケージは、それ自体がテストなので、別の箱を作らない
export function isTestOnly(pkg: Package) {
  return pkg.files === pkg.testFiles;
}

// import のパスには空白を書けないので、パッケージの path と重ならない
export function testBoxOf(pkg: Package) {
  return isTestOnly(pkg) ? pkg.path : `${pkg.path} test`;
}
