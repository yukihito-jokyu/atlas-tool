import type { ReactNode } from "react";

// 形は画面案の SVG のまま。色は文字の色を受け継ぐ
function Icon({ size, strokeWidth = "1.8", children }: { size: number; strokeWidth?: string; children: ReactNode }) {
  return (
    <svg
      aria-hidden="true"
      width={size}
      height={size}
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth={strokeWidth}
      strokeLinecap="round"
      strokeLinejoin="round"
    >
      {children}
    </svg>
  );
}

const menuIconSize = 20;
const smallIconSize = 16;
const checkIconSize = 18;
const logoIconSize = 18;
const stateIconSize = 30;
const startIconSize = 56;
const warningIconSize = 14;

const graphPaths = (
  <>
    <circle cx="6" cy="6" r="2.5" />
    <circle cx="18" cy="6" r="2.5" />
    <circle cx="12" cy="18" r="2.5" />
    <path d="M8 7.5l3 8M16 7.5l-3 8" />
  </>
);

export function LogoIcon() {
  return (
    <Icon size={logoIconSize} strokeWidth="2">
      {graphPaths}
    </Icon>
  );
}

export function StartIcon() {
  return <Icon size={startIconSize}>{graphPaths}</Icon>;
}

export function GraphIcon() {
  return <Icon size={menuIconSize}>{graphPaths}</Icon>;
}

export function DiffIcon() {
  return (
    <Icon size={menuIconSize}>
      <path d="M6 3v12" />
      <circle cx="6" cy="18" r="3" />
      <circle cx="18" cy="6" r="3" />
      <path d="M18 9a9 9 0 0 1-9 9" />
    </Icon>
  );
}

export function EntryIcon() {
  return (
    <Icon size={menuIconSize}>
      <path d="M15 3h4a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2h-4" />
      <path d="M10 17l5-5-5-5" />
      <path d="M15 12H3" />
    </Icon>
  );
}

export function HotspotIcon() {
  return (
    <Icon size={menuIconSize}>
      <path d="M12 3l10 18H2z" />
      <path d="M12 10v5M12 18h.01" />
    </Icon>
  );
}

export function TourIcon() {
  return (
    <Icon size={menuIconSize}>
      <path d="M4 5a2 2 0 0 1 2-2h13v16H6a2 2 0 0 0-2 2z" />
      <path d="M4 19V5" />
      <path d="M9 8h6" />
    </Icon>
  );
}

export function RulesIcon() {
  return (
    <Icon size={menuIconSize}>
      <path d="M12 3l9 5-9 5-9-5z" />
      <path d="M3 13l9 5 9-5" />
    </Icon>
  );
}

export function ProjectSettingsIcon() {
  return (
    <Icon size={menuIconSize}>
      <circle cx="12" cy="12" r="3" />
      <path d="M19.4 15a1.7 1.7 0 0 0 .3 1.8l.1.1a2 2 0 1 1-2.8 2.8l-.1-.1a1.7 1.7 0 0 0-1.8-.3 1.7 1.7 0 0 0-1 1.5V21a2 2 0 1 1-4 0v-.1a1.7 1.7 0 0 0-1.1-1.5 1.7 1.7 0 0 0-1.8.3l-.1.1a2 2 0 1 1-2.8-2.8l.1-.1a1.7 1.7 0 0 0 .3-1.8 1.7 1.7 0 0 0-1.5-1H3a2 2 0 1 1 0-4h.1a1.7 1.7 0 0 0 1.5-1.1 1.7 1.7 0 0 0-.3-1.8l-.1-.1a2 2 0 1 1 2.8-2.8l.1.1a1.7 1.7 0 0 0 1.8.3H9a1.7 1.7 0 0 0 1-1.5V3a2 2 0 1 1 4 0v.1a1.7 1.7 0 0 0 1 1.5 1.7 1.7 0 0 0 1.8-.3l.1-.1a2 2 0 1 1 2.8 2.8l-.1.1a1.7 1.7 0 0 0-.3 1.8V9a1.7 1.7 0 0 0 1.5 1H21a2 2 0 1 1 0 4h-.1a1.7 1.7 0 0 0-1.5 1z" />
    </Icon>
  );
}

export function SettingsIcon() {
  return (
    <Icon size={logoIconSize}>
      <circle cx="12" cy="12" r="3" />
      <path d="M12 3v3M12 18v3M3 12h3M18 12h3M5.6 5.6l2.2 2.2M16.2 16.2l2.2 2.2M18.4 5.6l-2.2 2.2M7.8 16.2l-2.2 2.2" />
    </Icon>
  );
}

export function ChevronIcon() {
  return (
    <Icon size={smallIconSize}>
      <path d="M6 9l6 6 6-6" />
    </Icon>
  );
}

// 欄を閉じる印と開く印
export function CloseLeftIcon() {
  return (
    <Icon size={checkIconSize}>
      <path d="M15 6l-6 6 6 6" />
    </Icon>
  );
}

export function OpenRightIcon() {
  return (
    <Icon size={smallIconSize}>
      <path d="M9 6l6 6-6 6" />
    </Icon>
  );
}

export function PlusIcon() {
  return (
    <Icon size={smallIconSize}>
      <path d="M12 5v14M5 12h14" />
    </Icon>
  );
}

export function MinusIcon() {
  return (
    <Icon size={smallIconSize}>
      <path d="M5 12h14" />
    </Icon>
  );
}

export function CheckIcon() {
  return (
    <Icon size={checkIconSize}>
      <path d="M5 12l5 5 9-10" />
    </Icon>
  );
}

export function CircleCheckIcon() {
  return (
    <Icon size={checkIconSize}>
      <circle cx="12" cy="12" r="9" />
      <path d="M8 12l3 3 5-6" />
    </Icon>
  );
}

export function SearchIcon() {
  return (
    <Icon size={menuIconSize}>
      <circle cx="11" cy="11" r="7" />
      <path d="M20 20l-3.5-3.5" />
    </Icon>
  );
}

export function MoreIcon() {
  return (
    <Icon size={menuIconSize} strokeWidth="3">
      <path d="M6 12h.01M12 12h.01M18 12h.01" />
    </Icon>
  );
}

const stageIconSize = 20;

export function StageDoneIcon() {
  return (
    <Icon size={stageIconSize}>
      <circle cx="12" cy="12" r="9" />
      <path d="M8 12l3 3 5-6" />
    </Icon>
  );
}

export function StageRunningIcon() {
  return (
    <Icon size={stageIconSize} strokeWidth="2">
      <path d="M12 3a9 9 0 1 1-9 9" />
    </Icon>
  );
}

// 晴天の EmptyState の線画
export function EmptyIcon() {
  return (
    <Icon size={stateIconSize} strokeWidth="1.6">
      <path d="M3.5 13.5l2.6-7.2a2 2 0 011.9-1.3h8a2 2 0 011.9 1.3l2.6 7.2v4a2 2 0 01-2 2h-13a2 2 0 01-2-2z" />
      <path d="M3.5 13.5h4.5l1.5 2.5h5l1.5-2.5h4.5" />
    </Icon>
  );
}

// 晴天の状態の印「丸に !」。画面案の「解析できませんでした」と同じ形
export function ErrorIcon() {
  return (
    <Icon size={stateIconSize} strokeWidth="1.6">
      <circle cx="12" cy="12" r="9" />
      <path d="M12 7v6M12 16.5h.01" />
    </Icon>
  );
}

// 説明の印。画面案の読む順番の、下の説明と同じ形
export function InfoIcon() {
  return (
    <Icon size={menuIconSize}>
      <circle cx="12" cy="12" r="9" />
      <path d="M12 8v5M12 16h.01" />
    </Icon>
  );
}

const warningPaths = (
  <>
    <path d="M12 3l10 18H2z" />
    <path d="M12 10v5M12 18h.01" />
  </>
);

// 「要確認」の印。画面案のつながりの図と同じ形
export function WarningIcon() {
  return <Icon size={warningIconSize}>{warningPaths}</Icon>;
}

// 構造のルールの、違反があるルールの印。形は「要確認」と同じで、画面案の大きさにする
export function ViolatedIcon() {
  return <Icon size={menuIconSize}>{warningPaths}</Icon>;
}

export function FolderIcon() {
  return (
    <Icon size={checkIconSize}>
      <path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z" />
    </Icon>
  );
}

export function FileIcon() {
  return (
    <Icon size={smallIconSize}>
      <path d="M14 3H6v18h12V7z" />
      <path d="M14 3v4h4" />
    </Icon>
  );
}
