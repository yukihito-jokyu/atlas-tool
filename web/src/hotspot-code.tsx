// 注意するファイルの左のコード（画面案 Fin-Hotspot）
import type { CodeResponse } from "./api-types";
import { CodeView } from "./code-view";
import { CodeOf } from "./file-code";
import { graphHref } from "./screens";
import type { Retry } from "./state-view";

function showCode(code: CodeResponse, file: string) {
  // 解析の後に書き換えたファイルでは、行がずれて別の名前に付くので、印を出さない
  const uses = code.changed ? [] : (code.uses ?? []);
  return (
    <CodeView
      path={file}
      lines={code.lines ?? []}
      functions={code.functions?.length ?? 0}
      types={code.types}
      selected={null}
      line={0}
      changed={code.changed}
      // 下線の名前は、右の図で定義先を選ぶものなので、図のないこの画面では付けない
      definitions={[]}
      paramsOf={() => ({})}
      hint=""
      uses={uses}
      foot={
        <p className="hotspot-code-foot">
          {uses.length > 0 && <span>右の印は、その名前を使っているファイルの数です。</span>}
          <a href={graphHref({ unit: "file", file })}>つながりで見る</a>
        </p>
      }
    />
  );
}

export function HotspotCode({ file, ...retry }: Retry & { file: string }) {
  return <CodeOf {...retry} file={file} show={showCode} />;
}
