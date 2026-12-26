#!/usr/bin/env python3
"""Generate the InkDock （墨舱） fnOS icon.
Design: deep-ink rounded square, stacked shipping containers (teal/blue/red)
with corrugation lines, vermilion seal with 舱. Drawn at 1024, downscaled."""
from pathlib import Path
from PIL import Image, ImageDraw, ImageFont
S=1024; INK=(30,38,44,255); PAPER=(246,240,226,255); SEAL=(196,52,40,255)
TEAL=(64,122,116,255); BLUE=(84,112,140,255); GOLD=(201,162,75,255)
FONT="/usr/share/fonts/opentype/noto/NotoSansCJK-Bold.ttc"
def container(d,x,y,w,h,color):
    d.rounded_rectangle([x,y,x+w,y+h],radius=26,fill=color)
    for i in range(1,6):
        lx=x+w*i//6
        d.line([lx,y+22,lx,y+h-22],fill=(0,0,0,60),width=14)
    d.rounded_rectangle([x,y,x+w,y+h],radius=26,outline=(0,0,0,70),width=8)
def draw():
    img=Image.new("RGBA",(S,S),(0,0,0,0)); d=ImageDraw.Draw(img)
    d.rounded_rectangle([0,0,S,S],radius=200,fill=INK)
    container(d,250,238,524,190,TEAL)
    container(d,170,448,684,200,BLUE)
    container(d,250,668,524,190,GOLD)
    seal=[668,700,856,888]
    d.rounded_rectangle(seal,radius=36,fill=SEAL)
    try:
        font=ImageFont.truetype(FONT,132)
        d.text(((seal[0]+seal[2])/2,(seal[1]+seal[3])/2),"舱",font=font,fill=PAPER,anchor="mm")
    except OSError: pass
    return img
def main():
    here=Path(__file__).resolve().parent
    img=draw()
    img.resize((256,256),Image.LANCZOS).save(here/"ICON_256.PNG")
    img.resize((64,64),Image.LANCZOS).save(here/"ICON.PNG")
    ui=here/"app"/"ui"/"images"; ui.mkdir(parents=True,exist_ok=True)
    img.resize((256,256),Image.LANCZOS).save(ui/"icon_256.png")
    img.resize((64,64),Image.LANCZOS).save(ui/"icon_64.png")
    print("icons done")
if __name__=="__main__": main()
