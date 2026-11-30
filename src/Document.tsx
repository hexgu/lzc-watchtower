import type { ParentProps } from 'solid-js';
import { HydrationScript } from '@solidjs/web';

export default function Document(props: ParentProps) {
  return (
    <html lang="zh-CN">
      <head>
        <meta charset="utf-8" />
        <meta name="viewport" content="width=device-width, initial-scale=1" />
        <link rel="icon" href="/favicon.ico" />
        <meta name="theme-color" content="#0a0f1c" />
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
