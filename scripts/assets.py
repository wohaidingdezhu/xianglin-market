"""Generate original product illustrations with Python's standard library only."""
import math, struct, zlib, pathlib, shutil
ROOT=pathlib.Path(__file__).resolve().parents[1]
W,H=600,440
BG={'bike':'e9efea','chair':'eeeae3','camera':'e9edf0','washer':'e6ebee','tools':'e8ece1','lamp':'eee9e2','stroller':'ece9e7','pot':'e7eee7'}
def rgb(c):return tuple(bytes.fromhex(c))
def image(kind):
 bg=rgb(BG[kind]); px=bytearray(bg*(W*H))
 def dot(x,y,c):
  if 0<=x<W and 0<=y<H:px[(y*W+x)*3:(y*W+x)*3+3]=bytes(rgb(c))
 def ellipse(cx,cy,rx,ry,c):
  for y in range(max(0,int(cy-ry)),min(H,int(cy+ry+1))):
   dx=rx*math.sqrt(max(0,1-((y-cy)/ry)**2))
   for x in range(max(0,int(cx-dx)),min(W,int(cx+dx+1))):dot(x,y,c)
 def poly(points,c):
  for y in range(max(0,int(min(p[1] for p in points))), min(H,int(max(p[1] for p in points))+1)):
   intersections=[]
   for i,(x1,y1) in enumerate(points):
    x2,y2=points[(i+1)%len(points)]
    if (y1<=y<y2) or (y2<=y<y1):intersections.append(x1+(y-y1)*(x2-x1)/(y2-y1))
   intersections.sort()
   for i in range(0,len(intersections)-1,2):
    for x in range(max(0,int(intersections[i])),min(W,int(intersections[i+1])+1)):dot(x,y,c)
 def rect(x,y,w,h,c):poly([(x,y),(x+w,y),(x+w,y+h),(x,y+h)],c)
 def line(x1,y1,x2,y2,c,width=8):
  n=max(1,int(math.hypot(x2-x1,y2-y1)))
  for i in range(n+1):ellipse(x1+(x2-x1)*i/n,y1+(y2-y1)*i/n,width/2,width/2,c)
 ellipse(300,365,190,15,'d3d9d1')
 if kind=='bike':
  for x in [158,438]:
   ellipse(x,279,81,81,'303b37');ellipse(x,279,68,68,BG[kind]);ellipse(x,279,4,4,'60736b')
   for a in range(0,360,30):line(x,279,x+66*math.cos(math.radians(a)),279+66*math.sin(math.radians(a)),'a1afa5',2)
  for a,b in [((158,279),(236,174)),((236,174),(286,279)),((286,279),(158,279)),((236,174),(391,174)),((391,174),(286,279)),((391,174),(438,279))]:line(*a,*b,'658d76',13)
  line(236,174,223,139,'546259',9);line(198,138,251,138,'443a30',13);line(391,174,380,129,'5a6c62',9);line(380,129,407,119,'5a6c62',9);line(407,119,429,122,'443a30',9)
  ellipse(286,279,22,22,'7b8d7d');line(286,279,313,300,'3e4f46',7);line(304,300,326,300,'384b40',7)
  poly([(405,137),(463,137),(453,179),(414,179)],'aa835e');line(405,137,463,137,'846548',5)
 elif kind=='chair':
  for x,y,x2,y2 in [(211,282,190,365),(370,282,394,365),(221,241,230,346),(359,241,357,347)]:line(x,y,x2,y2,'a1774e',17)
  poly([(202,238),(359,230),(392,275),(224,289)],'c59a69');line(224,289,392,275,'a47b50',12)
  line(213,104,220,248,'a67f54',18);line(359,100,361,240,'a67f54',18)
  poly([(213,103),(360,99),(360,163),(217,170)],'c9a779');line(226,117,344,114,'d9bb93',5)
 elif kind=='camera':
  rect(157,183,284,144,'303b3e');rect(155,174,285,31,'75817d');poly([(222,174),(245,146),(315,146),(338,174)],'65736c');rect(181,164,35,12,'46534e');rect(365,185,49,24,'d8e3df')
  ellipse(295,253,84,84,'202b2d');ellipse(295,253,71,71,'82978e');ellipse(295,253,60,60,'263b39');ellipse(295,253,43,43,'3d5d58');ellipse(283,239,20,20,'6c8e82');ellipse(275,230,8,8,'bacabe');rect(174,218,24,78,'44524c')
 elif kind=='washer':
  rect(196,97,211,258,'f7f9f7');poly([(196,97),(225,80),(428,80),(407,97)],'ffffff');poly([(407,97),(428,80),(428,333),(407,355)],'becdcd');rect(208,113,186,45,'dbe3df');rect(220,122,56,17,'bac9c2');ellipse(364,135,15,15,'7e9990')
  ellipse(301,249,82,82,'adbfba');ellipse(301,249,69,69,'f3f5f1');ellipse(301,249,57,57,'415951');ellipse(301,249,44,44,'637b74');ellipse(281,229,13,20,'94aaa0');rect(225,335,29,5,'c4d1ca')
 elif kind=='tools':
  line(210,112,341,348,'b89568',16);poly([(192,80),(215,72),(243,119),(207,141),(182,112)],'687a6b');line(378,94,259,339,'b89568',16);poly([(235,318),(281,331),(265,383),(207,366)],'627d6c');line(344,114,401,87,'596d59',10);line(401,87,420,106,'596d59',9)
 elif kind=='lamp':
  ellipse(306,350,89,14,'7d897a');line(304,343,304,239,'84927f',16);line(304,244,365,157,'84927f',15);ellipse(365,157,12,12,'566f59');poly([(272,126),(360,132),(408,213),(237,197)],'6f8c70');ellipse(323,206,86,17,'dfd2a5');ellipse(323,208,33,8,'f6e7bc')
 elif kind=='stroller':
  for x in [206,393]:ellipse(x,342,30,30,'48574e');ellipse(x,342,17,17,'b1bdb3')
  line(200,333,365,206,'7d8c80',13);line(393,333,230,183,'7d8c80',13);line(365,206,399,124,'7d8c80',11);line(399,124,425,121,'48574e',11)
  poly([(224,206),(352,211),(330,287),(236,275)],'ab9b83');poly([(212,202),(212,173),(229,135),(272,111),(316,122),(347,158),(352,211)],'b9ad95');line(212,202,352,211,'8f896f',6)
 elif kind=='pot':
  for x,y,s,c in [(215,280,1,'b78c6f'),(360,282,.8,'e1c7a6'),(306,340,.65,'7d9282')]:
   poly([(x-54*s,y-67*s),(x+54*s,y-67*s),(x+40*s,y+34*s),(x-40*s,y+34*s)],c);ellipse(x,y-67*s,55*s,12*s,'d5b896');ellipse(x,y-67*s,45*s,7*s,'6c6653')
   line(x,y-72*s,x,y-166*s,'587856',5)
   for dx,dy in [(-23,-122),(22,-144),(-20,-165),(18,-183)]:ellipse(x+dx*s,y+dy*s,23*s,11*s,'7f9a6e')
 data=b''.join(b'\x00'+bytes(px[y*W*3:(y+1)*W*3]) for y in range(H))
 def chunk(t,d):return struct.pack('>I',len(d))+t+d+struct.pack('>I',zlib.crc32(t+d)&0xffffffff)
 png=b'\x89PNG\r\n\x1a\n'+chunk(b'IHDR',struct.pack('>IIBBBBB',W,H,8,2,0,0,0))+chunk(b'IDAT',zlib.compress(data,9))+chunk(b'IEND',b'')
 (ROOT/'src/assets'/(kind+'.png')).write_bytes(png)
for kind in BG:image(kind)
print('Generated 8 original illustrations for the React app')
