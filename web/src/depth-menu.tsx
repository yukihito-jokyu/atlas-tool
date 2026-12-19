import { CheckIcon, ChevronIcon } from "./icons";
import { depths, useDepth } from "./map-views";
import { useMenuButton } from "./menu-button";

const name = "たどる深さ";

// FUN-03。画面案 Fin-DepthMenu
export function DepthMenu() {
  const [depth, setDepth] = useDepth();
  const menu = useMenuButton();
  const label = depths.find(({ value }) => value === depth)?.label;

  return (
    <span className="switch">
      <button type="button" className="project-button" aria-label={`${name} ${label}`} {...menu.buttonProps}>
        {label}
        <ChevronIcon />
      </button>
      {menu.isOpen && (
        <div className="project-menu depth-menu" aria-label={name} {...menu.menuProps}>
          {depths.map((item) => (
            <button
              key={item.value}
              type="button"
              role="menuitem"
              className="project-menu-item switch-item"
              aria-current={item.value === depth ? "true" : undefined}
              onClick={() => {
                menu.close();
                setDepth(item.value);
              }}
            >
              <span className="switch-name">
                {item.label}
                <span className="project-menu-hint">{item.hint}</span>
              </span>
              {item.value === depth && <CheckIcon />}
            </button>
          ))}
        </div>
      )}
    </span>
  );
}
