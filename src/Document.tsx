import type { ParentProps } from 'solid-js';
import { HydrationScript } from '@solidjs/web';

export default function Document(props: ParentProps) {
  return (
    <html lang="zh-CN">
      <head>
        <meta charset="utf-8" />
        <meta name="viewport" content="width=device-width, initial-scale=1, viewport-fit=cover" />
        <meta name="color-scheme" content="light dark" />
        <meta name="theme-color" content="#F5F5F7" media="(prefers-color-scheme: light)" />
        <meta name="theme-color" content="#0B0E14" media="(prefers-color-scheme: dark)" />
        <meta name="lzcapp-disable-dark" content="false" />
        <meta name="lzcapp-navigation-bar-scheme" content="statusBarOnly" />
        <meta name="lzcapp-state-bar-scheme" content="default" />
        <meta name="lzcapp-state-bar-color" content="#F5F5F7" />
        <meta name="lzcapp-state-bar-color-dark" content="#0B0E14" />
        <link rel="icon" href="/favicon.ico" />
        <meta
          name="description"
          content="懒猫微服应用自动更新器：监控镜像、重打包 LPK，并通过平台 InstallLPK 覆盖安装。"
        />
        <title>懒猫 Watchtower</title>
        <HydrationScript />
      </head>
      <body>{props.children}</body>
    </html>
  );
}
