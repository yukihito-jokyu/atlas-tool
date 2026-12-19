// 関数の単位では、呼ばれていない関数も選べるように、関数の宣言の名前も、下線の名前と同じく押せるようにする
import type { CodeFunction, CodeResponse, CodeToken } from "./api-types";

const declaration = /^(func\s*(?:\([^)]*\)\s*)?)([\p{L}_][\p{L}\p{N}_]*)/u;

// at 文字目から始まる name を、定義を指す字句に分ける。注釈や文字列の字句の中にはない
function split(tokens: CodeToken[], at: number, name: string, definition: number) {
  let start = 0;
  return tokens.flatMap((token) => {
    const from = at - start;
    start += token.text.length;
    if (from < 0 || from >= token.text.length || token.definition !== undefined) {
      return [token];
    }
    return [
      { ...token, text: token.text.slice(0, from) },
      { ...token, text: name, definition },
      { ...token, text: token.text.slice(from + name.length) },
    ].filter(({ text }) => text !== "");
  });
}

export function withDeclaredNames(code: CodeResponse, file: string): Pick<CodeResponse, "lines" | "definitions"> {
  const lines = [...(code.lines ?? [])];
  const definitions = [...(code.definitions ?? [])];
  const declare = ({ fullName, startLine, endLine }: CodeFunction) => {
    // レシーバーの途中で改行していると、名前は func の行より下にある
    const first = startLine - 1;
    const text = lines.slice(first, endLine).map((tokens) => (tokens ?? []).map((token) => token.text).join(""));
    const [, before = "", name = ""] = declaration.exec(text.join("\n")) ?? [];
    // 解析の後に書き換えて行がずれると、別の関数の宣言に当たることがある
    if (name !== "" && fullName.endsWith(`.${name}`)) {
      const above = before.split("\n");
      const index = first + above.length - 1;
      lines[index] = split(lines[index] ?? [], above.at(-1)?.length ?? 0, name, definitions.length);
      definitions.push({ file, line: startLine, function: fullName });
    }
  };
  for (const fn of code.functions ?? []) {
    declare(fn);
  }
  return { lines, definitions };
}
