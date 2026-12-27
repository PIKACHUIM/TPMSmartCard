<#
 scripts/Patch-SetupManifest.ps1 —— 把 Inno 安装包外层 manifest 改为 requireAdministrator
 ---------------------------------------------------------------------------
 背景：Inno Setup 7 自带的 SetupLdr.e32 / SetupLdr.e64 的 RT_MANIFEST 固定为
 requestedExecutionLevel="asInvoker"，即使 [Setup] 里写了 PrivilegesRequired=admin，
 最终 setup.exe 自身也不带 requireAdministrator 清单（双击无盾牌，只在启动后内部请求提权）。

 这里在编译完成后原位改写 setup.exe 的 RT_MANIFEST 资源（要求新内容不超过原资源大小，
 只覆盖 .rsrc 内同一段数据并补齐空格，不改动 PE 节布局与尾部追加的安装数据），
 使其 manifest 为 requireAdministrator。

 用法：
   .\scripts\Patch-SetupManifest.ps1 -Path release\TPMSmartCard-v2.0-winnt-x64-setup.exe
   .\scripts\Patch-SetupManifest.ps1 -Path ... -Check   # 只检查，不改文件
#>
param(
    [Parameter(Mandatory = $true)][string]$Path,
    [string]$Level = 'requireAdministrator',
    [switch]$Check
)

$ErrorActionPreference = 'Stop'

if (-not (Test-Path -LiteralPath $Path -PathType Leaf)) {
    Write-Error "找不到安装包：$Path"
    exit 1
}

if (-not ('TPMSmartCard.Tools.SetupManifest' -as [type])) {
    Add-Type -Language CSharp -TypeDefinition @'
using System;
using System.Collections.Generic;
using System.IO;
using System.Text;
using System.Text.RegularExpressions;

namespace TPMSmartCard.Tools
{
    public static class SetupManifest
    {
        private struct Section
        {
            public uint VirtualAddress;
            public uint VirtualSize;
            public uint SizeOfRawData;
            public uint PointerToRawData;
        }

        private class ManifestResource
        {
            public int FileOffset;
            public int Size;
            public string Text;
        }

        private static uint ReadU32(byte[] d, int o) { return BitConverter.ToUInt32(d, o); }
        private static ushort ReadU16(byte[] d, int o) { return BitConverter.ToUInt16(d, o); }

        private static int RvaToOffset(byte[] data, List<Section> sections, uint rva)
        {
            foreach (Section s in sections)
            {
                uint span = Math.Max(s.VirtualSize, s.SizeOfRawData);
                if (rva >= s.VirtualAddress && (ulong)rva < (ulong)s.VirtualAddress + span)
                {
                    long off = (long)s.PointerToRawData + (long)(rva - s.VirtualAddress);
                    if (off >= 0 && off < data.Length) return (int)off;
                }
            }
            throw new InvalidDataException("RVA 0x" + rva.ToString("X") + " not mapped");
        }

        private static int FindIdEntry(byte[] data, int dirOff, uint id)
        {
            int named = ReadU16(data, dirOff + 12);
            int ids = ReadU16(data, dirOff + 14);
            for (int i = 0; i < ids; i++)
            {
                int e = dirOff + 16 + (named + i) * 8;
                uint nameOrId = ReadU32(data, e);
                if ((nameOrId & 0x80000000u) == 0 && nameOrId == id) return e;
            }
            return -1;
        }

        private static List<ManifestResource> FindManifests(byte[] data)
        {
            if (data.Length < 0x100 || data[0] != (byte)'M' || data[1] != (byte)'Z')
                throw new InvalidDataException("不是有效的 PE 文件（缺少 MZ）");
            int pe = (int)ReadU32(data, 0x3C);
            if (pe < 0 || pe + 24 > data.Length || ReadU32(data, pe) != 0x00004550u)
                throw new InvalidDataException("不是有效的 PE 文件（缺少 PE 签名）");
            int numSections = ReadU16(data, pe + 6);
            int optSize = ReadU16(data, pe + 20);
            int opt = pe + 24;
            if (opt + optSize > data.Length) throw new InvalidDataException("PE 可选头越界");
            ushort magic = ReadU16(data, opt);
            int dirOff;
            if (magic == 0x10b) dirOff = opt + 96;
            else if (magic == 0x20b) dirOff = opt + 112;
            else throw new InvalidDataException("未知 PE 可选头 magic: 0x" + magic.ToString("X"));
            if (dirOff + 24 > opt + optSize) throw new InvalidDataException("PE 数据目录越界");
            uint resRva = ReadU32(data, dirOff + 2 * 8);
            uint resSize = ReadU32(data, dirOff + 2 * 8 + 4);
            if (resRva == 0 || resSize == 0) throw new InvalidDataException("PE 不含资源目录");

            int secOff = opt + optSize;
            List<Section> sections = new List<Section>();
            for (int i = 0; i < numSections; i++)
            {
                int o = secOff + i * 40;
                if (o + 40 > data.Length) throw new InvalidDataException("节表越界");
                Section s = new Section();
                s.VirtualSize = ReadU32(data, o + 8);
                s.VirtualAddress = ReadU32(data, o + 12);
                s.SizeOfRawData = ReadU32(data, o + 16);
                s.PointerToRawData = ReadU32(data, o + 20);
                sections.Add(s);
            }

            int resBase = RvaToOffset(data, sections, resRva);
            List<ManifestResource> results = new List<ManifestResource>();
            int typeEntry = FindIdEntry(data, resBase, 24u); // RT_MANIFEST
            if (typeEntry < 0) return results;
            uint typeTarget = ReadU32(data, typeEntry + 4);
            if ((typeTarget & 0x80000000u) == 0) return results;
            int typeDir = resBase + (int)(typeTarget & 0x7FFFFFFFu);

            int typeNamed = ReadU16(data, typeDir + 12);
            int typeIds = ReadU16(data, typeDir + 14);
            for (int i = 0; i < typeIds; i++)
            {
                int e = typeDir + 16 + (typeNamed + i) * 8;
                uint target = ReadU32(data, e + 4);
                if ((target & 0x80000000u) == 0) continue;
                int nameDir = resBase + (int)(target & 0x7FFFFFFFu);

                int nameNamed = ReadU16(data, nameDir + 12);
                int nameIds = ReadU16(data, nameDir + 14);
                for (int j = 0; j < nameIds; j++)
                {
                    int le = nameDir + 16 + (nameNamed + j) * 8;
                    uint lt = ReadU32(data, le + 4);
                    if ((lt & 0x80000000u) != 0) continue;
                    int dataEntry = resBase + (int)lt;
                    uint dataRva = ReadU32(data, dataEntry);
                    uint size = ReadU32(data, dataEntry + 4);
                    int fileOffset = RvaToOffset(data, sections, dataRva);
                    if (fileOffset < 0 || (long)fileOffset + size > data.Length)
                        throw new InvalidDataException("manifest 资源越界");
                    ManifestResource m = new ManifestResource();
                    m.FileOffset = fileOffset;
                    m.Size = (int)size;
                    m.Text = Encoding.UTF8.GetString(data, fileOffset, (int)size);
                    results.Add(m);
                }
            }
            return results;
        }

        private static string ReadLevels(List<ManifestResource> list)
        {
            List<string> levels = new List<string>();
            foreach (ManifestResource m in list)
            {
                Match mm = Regex.Match(m.Text, "<requestedExecutionLevel\\b[^>]*\\blevel\\s*=\\s*\"([^\"]+)\"");
                levels.Add(mm.Success ? mm.Groups[1].Value : "(none)");
            }
            return string.Join(",", levels.ToArray());
        }

        public static string Inspect(string path)
        {
            byte[] data = File.ReadAllBytes(path);
            List<ManifestResource> list = FindManifests(data);
            if (list.Count == 0) return "level=(none);manifests=0;size=0";
            int total = 0;
            foreach (ManifestResource m in list) total += m.Size;
            return "level=" + ReadLevels(list) + ";manifests=" + list.Count + ";size=" + total;
        }

        public static string Patch(string path, string newLevel)
        {
            byte[] data = File.ReadAllBytes(path);
            List<ManifestResource> list = FindManifests(data);
            if (list.Count == 0) throw new InvalidDataException("没有找到 RT_MANIFEST 资源");
            string oldLevels = ReadLevels(list);
            List<int> offsets = new List<int>();
            List<byte[]> payloads = new List<byte[]>();
            foreach (ManifestResource m in list)
            {
                Match lm = Regex.Match(m.Text, "<requestedExecutionLevel\\b[^>]*\\blevel\\s*=\\s*\"([^\"]+)\"");
                if (!lm.Success) throw new InvalidDataException("manifest 中没有 requestedExecutionLevel");
                if (lm.Groups[1].Value == newLevel) continue;
                string updated = Regex.Replace(m.Text,
                    "(<requestedExecutionLevel\\b[^>]*\\blevel\\s*=\\s*\")[^\"]*(\")",
                    "${1}" + newLevel + "${2}");
                byte[] b = Encoding.UTF8.GetBytes(updated);
                if (b.Length > m.Size)
                {
                    string compact = Regex.Replace(updated, ">\\s+<", "><");
                    b = Encoding.UTF8.GetBytes(compact);
                }
                if (b.Length > m.Size)
                {
                    string compact2 = Regex.Replace(Regex.Replace(updated, ">\\s+<", "><"), "\\s+", " ");
                    b = Encoding.UTF8.GetBytes(compact2);
                }
                if (b.Length > m.Size)
                    throw new InvalidDataException("新 manifest (" + b.Length + " bytes) 超过原资源大小 (" + m.Size + " bytes)，无法原位更新");
                byte[] padded = new byte[m.Size];
                Array.Copy(b, padded, b.Length);
                for (int i = b.Length; i < padded.Length; i++) padded[i] = 0x20;
                offsets.Add(m.FileOffset);
                payloads.Add(padded);
            }
            if (offsets.Count == 0) return "已符合要求：" + oldLevels;
            using (FileStream fs = new FileStream(path, FileMode.Open, FileAccess.ReadWrite, FileShare.None))
            {
                for (int i = 0; i < offsets.Count; i++)
                {
                    fs.Seek(offsets[i], SeekOrigin.Begin);
                    fs.Write(payloads[i], 0, payloads[i].Length);
                }
                fs.Flush(true);
            }
            byte[] after = File.ReadAllBytes(path);
            List<ManifestResource> verify = FindManifests(after);
            string newLevels = ReadLevels(verify);
            if (newLevels != newLevel)
                throw new InvalidDataException("manifest 改写校验失败：" + newLevels);
            return oldLevels + " -> " + newLevels;
        }
    }
}
'@
}

try {
    if ($Check) {
        $info = [TPMSmartCard.Tools.SetupManifest]::Inspect($Path)
        Write-Output $info
        if ($info -match '(^|;)level=' + [regex]::Escape($Level) + '(;|$)') { exit 0 }
        exit 2
    }
    $result = [TPMSmartCard.Tools.SetupManifest]::Patch($Path, $Level)
    Write-Output "manifest patched: $result"
    exit 0
} catch {
    Write-Error $_.Exception.Message
    exit 1
}
