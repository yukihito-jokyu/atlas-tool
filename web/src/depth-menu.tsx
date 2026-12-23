import { ChoiceMenu } from "./choice-menu";
import { useDepth } from "./map-views";
import { depths } from "./project-defaults";

// FUN-03。画面案 Fin-DepthMenu
export function DepthMenu() {
  const [depth, setDepth] = useDepth();
  return <ChoiceMenu name="たどる深さ" choices={depths} value={depth} onChoose={setDepth} />;
}
