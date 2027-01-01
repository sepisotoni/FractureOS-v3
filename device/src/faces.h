/* Data-only face packs. Exactly one 170 KB atlas is resident. No legacy UI. */
#define FACE_WIDGET_COUNT 3
typedef struct {int kind,x,y,w,h;} FaceWidget;
typedef struct { char atlas[64]; unsigned long hour_color,minute_color,background;
 int time_format,show_date,show_ampm,colon,date_x,date_y,date_scale;
 int layout,blink,hour_only,show_seconds,weight,studio_layout;
 int colon_x,colon_y,colon_gap,colon_size; int digit[4][4]; FaceWidget widgets[FACE_WIDGET_COUNT]; } Face;
static Face face;
static unsigned char *face_pixels;
static int face_ready;
static unsigned long atlas_hash;
static int identifier(const char *s){size_t i;if(!s[0]||strlen(s)>63||strstr(s,".."))return 0;
 for(i=0;s[i];i++)if(!((s[i]>='a'&&s[i]<='z')||(s[i]>='0'&&s[i]<='9')||s[i]=='-'||s[i]=='_'||s[i]=='.'))return 0;return 1;}
static int face_number(const char *s,int lo,int hi,int *n){char *end;long v;errno=0;v=strtol(s,&end,10);if(errno||end==s||*end||v<lo||v>hi)return 0;*n=(int)v;return 1;}
static void face_layout(Face *f,int layout){static const int stacked[4][4]={{55,0,100,120},{165,0,100,120},{55,120,100,120},{165,120,100,120}};static const int horizontal[4][4]={{4,35,70,170},{77,35,70,170},{173,35,70,170},{246,35,70,170}};
 f->layout=layout;f->studio_layout=0;if(layout==1){memcpy(f->digit,stacked,sizeof stacked);f->colon=0;}else if(layout==2){memcpy(f->digit,horizontal,sizeof horizontal);f->colon=1;f->colon_x=157;f->colon_y=95;f->colon_gap=42;f->colon_size=6;}}
static int face_widget(FaceWidget *out,const char *value){
 FaceWidget next;
 char tail;
 if(sscanf(value,"%d,%d,%d,%d,%d%c",&next.kind,&next.x,&next.y,&next.w,&next.h,&tail)!=5||
    next.kind<0||next.kind>7||next.x<0||next.x>=W||next.y<0||next.y>=H||
    next.w<32||next.w>W-next.x||next.h<14||next.h>H-next.y)return 0;
 *out=next;
 return 1;
}
static FaceWidget face_widget_at(const Face *f,int i){
 FaceWidget widget=f->widgets[i];
 if(!widget.w){widget.x=8+i*104;widget.y=208;widget.w=96;widget.h=23;}
 return widget;
}
static int face_field(Face *f,const char *key,const char *v){char *end;unsigned long c;int index,x,y,w,h;char extra;
 if(!strncmp(key,"widget",6)&&strlen(key)==7&&key[6]>='0'&&key[6]<'0'+FACE_WIDGET_COUNT)return face_widget(&f->widgets[key[6]-'0'],v);
 if(!strcmp(key,"layout")){if(!strcmp(v,"custom"))f->layout=0;else if(!strcmp(v,"stacked"))face_layout(f,1);else if(!strcmp(v,"horizontal"))face_layout(f,2);else return 0;return 1;}
 if(!strcmp(key,"atlas")){if(!identifier(v))return 0;strcpy(f->atlas,v);return 1;}
 if(!strcmp(key,"hour_color")||!strcmp(key,"minute_color")||!strcmp(key,"background")){if(strlen(v)!=6)return 0;c=strtoul(v,&end,16);if(*end||c>0xffffffUL)return 0;
 if(!strcmp(key,"hour_color"))f->hour_color=c;else if(!strcmp(key,"minute_color"))f->minute_color=c;else f->background=c;return 1;}
 if(strlen(key)==6&&!strncmp(key,"digit",5)&&key[5]>='0'&&key[5]<='3'){
 if(sscanf(v,"%d,%d,%d,%d%c",&x,&y,&w,&h,&extra)!=4||x<0||y<0||w<1||h<1||x>319||y>239||w>320-x||h>240-y)return 0;
 index=key[5]-'0';f->digit[index][0]=x;f->digit[index][1]=y;f->digit[index][2]=w;f->digit[index][3]=h;return 1;}
 if(!strcmp(key,"time_format")){if(strcmp(v,"12")&&strcmp(v,"24"))return 0;f->time_format=atoi(v);return 1;}
 #define FIELD(name,lo,hi) if(!strcmp(key,#name))return face_number(v,lo,hi,&f->name)
 FIELD(studio_layout,0,1);FIELD(weight,0,2);FIELD(show_seconds,0,1);FIELD(blink,0,1);FIELD(hour_only,0,1);FIELD(show_date,0,1);FIELD(show_ampm,0,1);FIELD(colon,0,1);FIELD(date_x,0,319);FIELD(date_y,0,233);FIELD(date_scale,1,4);
 FIELD(colon_x,0,319);FIELD(colon_y,0,239);FIELD(colon_gap,1,200);FIELD(colon_size,1,20);
 #undef FIELD
 return 0;}
static int face_read(const char *path,Face *f){FILE *fp=fopen(path,"r");char line[160],key[64],value[80],extra;int valid=1,count=0;if(!fp)return 0;
 while(fgets(line,sizeof line,fp)){
  char *entry=line;
  if(line[0]=='\n')continue;
  if(line[0]=='#'){
   if(strncmp(line,"#studio_layout=",15)&&strncmp(line,"#widget",7))continue;
   entry++;
  }
  if(++count>40||sscanf(entry,"%63[^=]=%79s %c",key,value,&extra)!=2||!face_field(f,key,value)){valid=0;break;}
 }
 if(ferror(fp))valid=0;fclose(fp);return valid&&count>=19&&f->atlas[0]&&f->time_format;}
static void face_path(char *p,size_t size,int user){const char *slash=strrchr(config_path,'/');
 if(user)snprintf(p,size,"%.*s/faces/%s.face",slash?(int)(slash-config_path):1,slash?config_path:".",cfg.face);
 else snprintf(p,size,"%s/%s.face",assets_path,cfg.face);}
static int face_atlas(const Face *f,unsigned char **out){char path[640],header[17];FILE *fp;unsigned char *data;
 if(!identifier(f->atlas))return 0;snprintf(path,sizeof path,"%s/%s",assets_path,f->atlas);fp=fopen(path,"rb");if(!fp)return 0;
 /* Fixed canonical PGM header deliberately bounds parsing and allocations. */
 if(fread(header,1,16,fp)!=16||memcmp(header,"P5\n1000 170\n255\n",16)){fclose(fp);return 0;}
 data=malloc(170000);if(!data){fclose(fp);return 0;}
 if(fread(data,1,170000,fp)!=170000||fgetc(fp)!=EOF||ferror(fp)){free(data);fclose(fp);return 0;}fclose(fp);*out=data;return 1;}
static int face_load(void){Face next;char path[640];unsigned char *data=NULL;memset(&next,0,sizeof next);next.weight=1;
 face_path(path,sizeof path,1);if(!face_read(path,&next)){memset(&next,0,sizeof next);next.weight=1;face_path(path,sizeof path,0);if(!face_read(path,&next))return 0;}
 if(!face_atlas(&next,&data))return 0;free(face_pixels);face_pixels=data;atlas_hash=content_hash(data,170000);face=next;face_ready=1;return 1;}
static int face_save(const Face *f){char path[640],tmp[650];FILE *fp;int i,ok;face_path(path,sizeof path,1);snprintf(tmp,sizeof tmp,"%s.new",path);fp=fopen(tmp,"w");if(!fp)return 0;
 fprintf(fp,"atlas=%s\nhour_color=%06lx\nminute_color=%06lx\nbackground=%06lx\ntime_format=%d\nshow_date=%d\nshow_ampm=%d\ncolon=%d\ndate_x=%d\ndate_y=%d\ndate_scale=%d\ncolon_x=%d\ncolon_y=%d\ncolon_gap=%d\ncolon_size=%d\n",f->atlas,f->hour_color,f->minute_color,f->background,f->time_format,f->show_date,f->show_ampm,f->colon,f->date_x,f->date_y,f->date_scale,f->colon_x,f->colon_y,f->colon_gap,f->colon_size);
 fprintf(fp,"layout=%s\nblink=%d\nhour_only=%d\n",f->layout==1?"stacked":f->layout==2?"horizontal":"custom",f->blink,f->hour_only);fprintf(fp,"show_seconds=%d\nweight=%d\n",f->show_seconds,f->weight);
 for(i=0;i<4;i++)fprintf(fp,"digit%d=%d,%d,%d,%d\n",i,f->digit[i][0],f->digit[i][1],f->digit[i][2],f->digit[i][3]);fprintf(fp,"#studio_layout=%d\n",f->studio_layout);
 for(i=0;i<FACE_WIDGET_COUNT;i++){FaceWidget w=face_widget_at(f,i);fprintf(fp,"#widget%d=%d,%d,%d,%d,%d\n",i,w.kind,w.x,w.y,w.w,w.h);}
 ok=fflush(fp)==0&&fsync(fileno(fp))==0;if(fclose(fp))ok=0;if(!ok||rename(tmp,path)){unlink(tmp);return 0;}return 1;}
static uint16_t face_color(unsigned long c){int scale=effective_profile()==2?45:100;return rgb(((c>>16)&255)*scale/100,((c>>8)&255)*scale/100,(c&255)*scale/100);}
static void face_digit(int digit,int rx,int ry,int rw,int rh,uint16_t color,int smooth){
    int x,y;
    unsigned char left[W],right[W];
#ifndef FRACTURE_RENDER_ONLY
    /* Cache coverage, never the underlying moving sky. Only the four
     * standard Horizon cells use this small, bounded fast path. */
    static struct {
        unsigned long hash;
        int value;
        unsigned char mask[78*110];
    } cells[4];
    int cell=rx==8?0:rx==73?1:rx==169?2:rx==234?3:-1;
    unsigned char *mask=NULL;
    int cached=0;
#else
    unsigned char *mask=NULL;
    int cached=0;
#endif
    if(rx<0 || ry<0 || rw<1 || rh<1 || rx>W-rw || ry>H-rh) return;
#ifndef FRACTURE_RENDER_ONLY
    if(smooth&&rw==78&&rh==110&&cell>=0&&atlas_hash){
        mask=cells[cell].mask;
        cached=cells[cell].hash==atlas_hash&&cells[cell].value==digit;
        cells[cell].hash=atlas_hash;
        cells[cell].value=digit;
    }
#endif

    if(smooth&&!cached){
        /* Four coverage samples per pixel, with division outside the inner loop. */
        for(x=0;x<rw;x++){
            left[x]=(4*x+1)*100/(4*rw);
            right[x]=(4*x+3)*100/(4*rw);
        }
    }
    for(y=0;y<rh;y++){
        int top=smooth&&!cached?(4*y+1)*170/(4*rh):0;
        int bottom=smooth&&!cached?(4*y+3)*170/(4*rh):0;
        const unsigned char *a=face_pixels+digit*100+top*1000;
        const unsigned char *b=face_pixels+digit*100+bottom*1000;
        for(x=0;x<rw;x++){
            int at=(ry+y)*W+rx+x;
            uint16_t dst=pixels[at];
            unsigned int alpha=0,inv;
            if(cached) alpha=mask[y*rw+x];
            else if(smooth){
                alpha=(a[left[x]]+a[right[x]]+b[left[x]]+b[right[x]]+2)/4;
                if(mask)mask[y*rw+x]=alpha;
            }else{
                /* Preserve the original face's 0..2px expansion within the cell. */
                int ox,oy;
                for(oy=-face.weight;oy<=face.weight;oy++)for(ox=-face.weight;ox<=face.weight;ox++){
                    int xx=x+ox,yy=y+oy;
                    unsigned int v;
                    if(xx<0 || xx>=rw || yy<0 || yy>=rh) continue;
                    v=face_pixels[(yy*170/rh)*1000+digit*100+xx*100/rw];
                    if(v>alpha) alpha=v;
                }
            }
            if(!alpha) continue;
            if(alpha==255){pixels[at]=color;continue;}
            inv=255-alpha;
            pixels[at]=(uint16_t)((blend_channel((dst>>11)*inv+(color>>11)*alpha)<<11) |
                (blend_channel(((dst>>5)&63)*inv+((color>>5)&63)*alpha)<<5) |
                blend_channel((dst&31)*inv+(color&31)*alpha));
        }
    }
}
/* Draw at final geometry; small labels are never shrunk with the framebuffer. */
static void face_draw_height(const struct tm *t,int height){int format=cfg.clock_format?cfg.clock_format:face.time_format,hour=t->tm_hour,only=face.hour_only&&t->tm_min==0,values[4],i,top=height<180&&face.show_date?22:0,draw_height=height-top,left=(W-W*draw_height/H)/2;int horizontal=!face.studio_layout&&(height<170||!strcmp(cfg.face,"neon")),hour_rects[2][4]={{38,0,120,240},{162,0,120,240}};char date[32];uint16_t bg=face_color(theme.face_colors?theme.background:face.background),label=face_color(theme.face_colors?theme.minute_color:face.minute_color);if(appearance_day){bg=rgb(245,247,250);label=rgb(7,55,100);}clock_background(bg,height);
 if(format==12){hour%=12;if(!hour)hour=12;}values[0]=hour/10;values[1]=hour%10;values[2]=t->tm_min/10;values[3]=t->tm_min%10;
 /* The hour-only digits are screen height: keep them clear of a top date. */
 if(only&&face.show_date&&!top&&face.date_y<60){int clear=face.date_y+ui_height(face.date_scale)+4;for(i=0;i<2;i++){hour_rects[i][1]=clear;hour_rects[i][3]=236-clear;}}
 for(i=0;i<(only?2:4);i++){int *r=only?hour_rects[i]:face.digit[i],rw=r[2]*draw_height/H,rh=r[3]*draw_height/H,rx=left+r[0]*draw_height/H,ry=top+r[1]*draw_height/H;uint16_t color; if(horizontal){rw=only?90:62;rh=draw_height-12;if(rh>140)rh=140;if(rh<8)rh=8;rx=only?64+i*102:8+i*72+(i>1?16:0);ry=top+(draw_height-rh)/2;} color=face_color(i<2?(theme.face_colors?theme.hour_color:face.hour_color):(theme.face_colors?theme.minute_color:face.minute_color));
 if(appearance_day)color=i<2?rgb(8,30,60):rgb(7,85,145);
 face_digit(values[i],rx,ry,rw,rh,color,0);}
 if((face.colon||horizontal)&&!only&&(!face.blink||t->tm_sec%2==0)){int size=face.colon_size*draw_height/H;if(horizontal){rect(157,top+draw_height/2-12,5,5,label);rect(157,top+draw_height/2+9,5,5,label);size=0;}if(size<1&&!horizontal)size=1;rect(left+face.colon_x*draw_height/H,top+face.colon_y*draw_height/H,size,size,face_color(theme.face_colors?theme.hour_color:face.hour_color));rect(left+face.colon_x*draw_height/H,top+(face.colon_y+face.colon_gap)*draw_height/H,size,size,label);}
 if(face.show_date){int tx,ty=top?2:face.date_y*height/H;strftime(date,sizeof date,"%a %d %b",t);tx=face.studio_layout?face.date_x:(W-(ui_font?ui_width(date,face.date_scale):(int)strlen(date)*6*face.date_scale))/2;if(ui_font&&tx+ui_width(date,face.date_scale)>W-6)tx=W-6-ui_width(date,face.date_scale);if(tx+ui_height(face.date_scale)>W)tx=W-ui_height(face.date_scale);if(ty+ui_height(face.date_scale)>height)ty=height-ui_height(face.date_scale);text(tx<0?0:tx,ty,date,face.date_scale,label);}
 if(face.show_seconds){snprintf(date,sizeof date,"%02d",t->tm_sec);text(W-28,height-20,date,1,label);}
 if(format==12&&(cfg.clock_format==12||face.show_ampm))text(W-28,height-(face.show_seconds?38:20),t->tm_hour<12?"AM":"PM",1,label);}
static void face_draw(const struct tm *t){face_draw_height(t,H);}
static void face_json(char *reply,size_t cap){int i;size_t used=(size_t)snprintf(reply,cap,"{\"atlas\":\"%s\",\"hour_color\":\"%06lx\",\"minute_color\":\"%06lx\",\"background\":\"%06lx\",\"time_format\":%d,\"show_date\":%d,\"show_ampm\":%d,\"colon\":%d,\"date_x\":%d,\"date_y\":%d,\"date_scale\":%d,\"colon_x\":%d,\"colon_y\":%d,\"colon_gap\":%d,\"colon_size\":%d",face.atlas,face.hour_color,face.minute_color,face.background,face.time_format,face.show_date,face.show_ampm,face.colon,face.date_x,face.date_y,face.date_scale,face.colon_x,face.colon_y,face.colon_gap,face.colon_size);
 if(used<cap)used+=(size_t)snprintf(reply+used,cap-used,",\"layout\":\"%s\",\"blink\":%d,\"hour_only\":%d",face.layout==1?"stacked":face.layout==2?"horizontal":"custom",face.blink,face.hour_only);
 if(used<cap)used+=(size_t)snprintf(reply+used,cap-used,",\"face_id\":\"%s\"",cfg.face);
 for(i=0;i<4&&used<cap;i++)used+=(size_t)snprintf(reply+used,cap-used,",\"digit%d\":\"%d,%d,%d,%d\"",i,face.digit[i][0],face.digit[i][1],face.digit[i][2],face.digit[i][3]);if(used<cap)used+=(size_t)snprintf(reply+used,cap-used,",\"show_seconds\":%d,\"weight\":%d,\"studio_layout\":%d",face.show_seconds,face.weight,face.studio_layout);
 for(i=0;i<FACE_WIDGET_COUNT&&used<cap;i++){
  FaceWidget w=face_widget_at(&face,i);
  used+=(size_t)snprintf(reply+used,cap-used,",\"widget%d\":\"%d,%d,%d,%d,%d\"",i,w.kind,w.x,w.y,w.w,w.h);
 }
 if(used<cap)snprintf(reply+used,cap-used,"}\n");
}
#ifndef FRACTURE_RENDER_ONLY
static int face_apply_studio(char *data){
 Face next=face;
 char *part,key[12],tail;
 int i;
 part=strsep(&data,"|");
 if(!part||sscanf(part,"%d,%d,%d,%d%c",&next.date_x,&next.date_y,&next.date_scale,&next.show_date,&tail)!=4||
    next.date_x<0||next.date_x>=W||next.date_y<0||next.date_y>233||
    next.date_scale<1||next.date_scale>4||next.show_date<0||next.show_date>1)return 0;
 for(i=0;i<4;i++){
  snprintf(key,sizeof key,"digit%d",i);
  part=strsep(&data,"|");
  if(!part||!face_field(&next,key,part))return 0;
 }
 for(i=0;i<FACE_WIDGET_COUNT;i++){
  part=strsep(&data,"|");
  if(!part||!face_widget(&next.widgets[i],part))return 0;
 }
 if(data)return 0;
 next.layout=0;next.studio_layout=1;
 if(!face_save(&next))return 0;
 face=next;
 return 1;
}
#endif
