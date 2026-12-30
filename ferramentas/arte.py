#!/usr/bin/env python3
"""Converte as imagens do hamster em braille colorido (só para desenvolvimento).

Uso: arte.py PASTA_DAS_IMAGENS PASTA_DE_SAIDA [previa.png]

Cada .txt tem o desenho e, depois de uma linha "---", um mapa do mesmo tamanho
com a cor de cada célula: . traço, p rosa, b marrom, d marrom escuro,
o dourado, a azul, k preto cheio.
"""
import sys
from pathlib import Path

import numpy as np
from PIL import Image, ImageDraw

# nome: (arquivo, recorte x0 y0 x1 y1, áreas a apagar, brilho máximo do traço, limiar)
ARTES = {
    "lingua": ("2.png", (150, 60, 1140, 793), [], 110, 0.42),
    "rindo": ("3.png", (4, 10, 216, 193), [], 165, 0.2),
    "lupa": ("4.png", (4, 185, 736, 722), [], 110, 0.38),
    "malicioso": ("5.png", (205, 340, 565, 668), [], 150, 0.2),
    "triste": ("6.png", (55, 335, 720, 814), [], 110, 0.36),
    "caderno": ("7.png", (75, 158, 625, 613), [(420, 550, 640, 613), (340, 575, 640, 613)], 120, 0.32),
    "detetive": ("8.png", (45, 45, 470, 470), [], 110, 0.4),
}
TAMANHOS = {"g": (56, 24), "p": (36, 14)}
CORES = {
    ".": (245, 240, 238), "p": (255, 160, 190), "b": (205, 150, 108), "d": (140, 88, 58),
    "o": (235, 190, 80), "a": (110, 185, 210), "k": (96, 84, 90),
}
BITS = [[0x01, 0x08], [0x02, 0x10], [0x04, 0x20], [0x40, 0x80]]


def retoca(nome, img):
    """Redesenha detalhes que somem na redução: a lupa do detetive e o galho."""
    d = ImageDraw.Draw(img)
    ouro, galho = (235, 185, 70), (205, 150, 108)
    if nome == "detetive":
        d.line((206, 424, 168, 456), fill="black", width=24)
        d.line((206, 424, 172, 452), fill=ouro, width=13)
        d.ellipse((184, 349, 278, 443), fill="black")
        d.ellipse((190, 355, 272, 437), fill=ouro)
        d.ellipse((203, 368, 259, 424), fill="white")
        d.line((216, 408, 246, 378), fill=(110, 185, 210), width=11)
    if nome == "triste":
        pts = [(76, 406), (165, 446)], [(205, 474), (235, 490), (262, 525), (300, 578), (340, 598),
               (400, 606), (500, 640), (545, 668), (590, 705), (718, 782)]
        for p in pts:
            d.line(p, fill=galho, width=13, joint="curve")


def classes(rgb, brilho):
    """Separa traço escuro e preenchimentos por cor."""
    r, g, b = (rgb[..., i].astype(int) for i in range(3))
    mx, mn = rgb.max(-1).astype(int), rgb.min(-1).astype(int)
    sat = mx - mn
    escuro = mx < brilho
    marrom_escuro = (r > 45) & (r < 125) & (r - b > 22)
    c = {
        "d": marrom_escuro,
        "p": (r > 200) & (r - g > 45) & (b > g),
        "b": (r > 150) & (r < 225) & (r - b > 50) & (g > b),
        "o": (r > 170) & (r - b > 85) & (r - g < 55) & (g > b),
        "a": (b - r > 30) & (b > 100),
    }
    c["b"] &= ~c["o"]
    return escuro & ~marrom_escuro & (sat < 60), c


def reduz(m, w, h):
    return np.asarray(Image.fromarray((m * 255).astype("uint8")).resize((w, h), Image.BOX)) / 255


def abre(m, n):
    """Só o miolo de áreas com mais de n pixels de espessura."""
    from PIL import ImageFilter
    im = Image.fromarray((m * 255).astype("uint8"))
    im = im.filter(ImageFilter.MinFilter(n)).filter(ImageFilter.MaxFilter(n))
    return np.asarray(im) > 127


def converte(img, caixa, apagar, brilho, lim, cols, lins):
    img = img.copy()
    d = ImageDraw.Draw(img)
    for a in apagar:
        d.rectangle(a, fill="white")
    img = img.crop(caixa)
    # Célula de terminal tem 1:2 e o braille 2x4 pontos: o ponto é quadrado.
    esc = min(cols * 2 / img.width, lins * 4 / img.height)
    w, h = round(img.width * esc), round(img.height * esc)
    rgb = np.asarray(img)
    traco, cor = classes(rgb, brilho)
    n = max(3, int(5 / esc) | 1)
    cheio = abre(traco, n)
    t = reduz(traco, w, h)
    fundo = {k: reduz(v, w, h) for k, v in cor.items()}
    preto = reduz(cheio, w, h) > 0.5
    lim = min(lim, 1.2 * esc)
    linha = t > lim
    W, H = -(-w // 2), -(-h // 4)
    des, mapa = [], []
    for cy in range(H):
        ld = lm = ""
        for cx in range(W):
            ys, xs = slice(cy * 4, min(h, cy * 4 + 4)), slice(cx * 2, min(w, cx * 2 + 2))
            forca = {k: v[ys, xs].mean() for k, v in fundo.items()}
            k = max(forca, key=forca.get)
            pintada = forca[k] > 0.3
            pk = preto[ys, xs].mean() > 0.6
            bits = 0
            for y in range(4):
                for x in range(2):
                    py, px = cy * 4 + y, cx * 2 + x
                    if py >= h or px >= w:
                        continue
                    on = (fundo[k][py, px] > 0.35 and not linha[py, px]) if pintada else linha[py, px]
                    bits |= BITS[y][x] * bool(on)
            ld += chr(0x2800 + bits)
            lm += k if pintada else "k" if pk else "."
        des.append(ld)
        mapa.append(lm)
    return des, mapa


def desenha(des, mapa, p=4):
    im = Image.new("RGB", (len(des[0]) * 2 * p, len(des) * 4 * p), (24, 20, 24))
    d = ImageDraw.Draw(im)
    for cy, (l, m) in enumerate(zip(des, mapa)):
        for cx, (ch, k) in enumerate(zip(l, m)):
            for y in range(4):
                for x in range(2):
                    if (ord(ch) - 0x2800) & BITS[y][x]:
                        a, b = (cx * 2 + x) * p, (cy * 4 + y) * p
                        d.ellipse((a, b, a + p - 1, b + p - 1), fill=CORES[k])
    return im


def main():
    ent, sai = Path(sys.argv[1]), Path(sys.argv[2])
    previas = []
    for nome, (arq, caixa, apagar, brilho, lim) in ARTES.items():
        src = Image.open(ent / arq).convert("RGBA")
        img = Image.new("RGB", src.size, "white")
        img.paste(src, mask=src.getchannel("A"))
        retoca(nome, img)
        for t, (c, l) in TAMANHOS.items():
            des, mapa = converte(img, caixa, apagar, brilho, lim, c, l)
            (sai / f"{nome}-{t}.txt").write_text("\n".join(des) + "\n---\n" + "\n".join(mapa) + "\n")
            previas.append(desenha(des, mapa))
    if len(sys.argv) > 3:
        larg = 460
        folha = Image.new("RGB", (larg * 4, 400 * 4), (60, 60, 70))
        for i, im in enumerate(previas):
            folha.paste(im, (i % 4 * larg, i // 4 * 400))
        folha.save(sys.argv[3])


main()
