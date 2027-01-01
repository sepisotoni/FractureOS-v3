/* FractureOS v3: small framebuffer clock and switch-operated launcher.
 * Original v3 code; Linux/Barcelona ioctl ABI supplied by the OpenTom SDK.
 */
#define _GNU_SOURCE
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <errno.h>
#include <stdint.h>
#include <signal.h>
#include <time.h>
#if defined(FRACTURE_RENDER_ONLY) && defined(_WIN32)
#include <io.h>
#define fsync _commit
#define unlink _unlink
#else
#include <unistd.h>
#endif
#ifndef FRACTURE_RENDER_ONLY
#include <fcntl.h>
#include <time.h>
#include <poll.h>
#include <sys/file.h>
#include <sys/mman.h>
#include <sys/ioctl.h>
#include <sys/soundcard.h>
#include <sys/socket.h>
#include <sys/un.h>
#include <sys/wait.h>
#include <sys/stat.h>
#include <sys/time.h>
#include <arpa/inet.h>
#include <netinet/in.h>
#include <sys/reboot.h>
#include <linux/fb.h>
#include <linux/input.h>
#ifdef __arm__
#include <asm/unistd.h>
#include <barcelona/Barc_Gpio.h>
#include <barcelona/Barc_pwm.h>
#include <barcelona/Barc_Battery.h>
#ifndef __NR_clock_gettime
#define __NR_clock_gettime (__NR_SYSCALL_BASE+263)
#endif
#endif
#endif /* device platform includes */
#ifndef FRACTURE_VERSION
#define FRACTURE_VERSION "0.1.22.7"
#endif
#define W 320
#define H 240
#define SOCK "/tmp/fracture-v3.sock"
#define CONTROL_LINE_SIZE 600
typedef struct {int offset,brightness,profile,theme,alarm_hour,alarm_minute,last_alarm_day;char face[32],theme_name[32];int hold_indicator,telemetry,weather,notifications,media,appearance,notice_seconds,menu_timeout;int quiet_mode,quiet_start,quiet_end,muted,bedside_brightness,previous_profile,wallpaper_contrast,clock_format,quiet_action,dynamic_brightness;} Settings;
static Settings cfg={0,30,0,0,-1,0,-1,"nunito","teal",1,1,1,1,1,0,10,30,0,1320,420,0,5,0,0,0,1,0};
static const char *config_path="/mnt/sdcard/fracture-v3/settings.cfg";
static const char *assets_path="/mnt/sdcard/fracture-v3/faces";
static const char *profiles[]={"minimal","desk","bedside"};
static const char *themes[]={"teal","amber","blue"};
static uint16_t pixels[W*H];
static uint16_t *wallpaper,*wallpaper_blur1,*wallpaper_blur2;
static unsigned long wallpaper_hash;
static int wallpaper_dim_pct=68,glass_blur_pct=50;
static unsigned long content_hash(const unsigned char *p,size_t n);
static void wallpaper_release(void){free(wallpaper);free(wallpaper_blur1);free(wallpaper_blur2);wallpaper=wallpaper_blur1=wallpaper_blur2=NULL;wallpaper_hash=0;}
static void wallpaper_blur_pass(const uint16_t *src,uint16_t *dst,int rad,int dim_pct){
 int x,y,dx,dy;uint16_t *tmp=malloc((size_t)W*H*2);
 if(!tmp){memcpy(dst,src,(size_t)W*H*2);return;}
 for(y=0;y<H;y++){for(x=0;x<W;x++){int r=0,g=0,b=0,cnt=0;
  for(dx=-rad;dx<=rad;dx++){int xx=x+dx;if(xx<0)xx=0;else if(xx>=W)xx=W-1;
   uint16_t p=src[y*W+xx];r+=(p>>11)&31;g+=(p>>5)&63;b+=p&31;cnt++;}
  tmp[y*W+x]=(uint16_t)(((r/cnt)<<11)|((g/cnt)<<5)|(b/cnt));}}
 for(y=0;y<H;y++){for(x=0;x<W;x++){int r=0,g=0,b=0,cnt=0;
  for(dy=-rad;dy<=rad;dy++){int yy=y+dy;if(yy<0)yy=0;else if(yy>=H)yy=H-1;
   uint16_t p=tmp[yy*W+x];r+=(p>>11)&31;g+=(p>>5)&63;b+=p&31;cnt++;}
  r=(r/cnt)*dim_pct/100;g=(g/cnt)*dim_pct/100;b=(b/cnt)*dim_pct/100;
  dst[y*W+x]=(uint16_t)((r<<11)|(g<<5)|b);}}
 free(tmp);
}
static void wallpaper_dim(uint16_t *buf,int pct){int i;if(pct<20)pct=20;if(pct>120)pct=120;for(i=0;i<W*H;i++){uint16_t p=buf[i];int r=((p>>11)&31)*pct/100,g=((p>>5)&63)*pct/100,b=(p&31)*pct/100;if(r>31)r=31;if(g>63)g=63;if(b>31)b=31;buf[i]=(uint16_t)((r<<11)|(g<<5)|b);}}
static void wallpaper_path(char *path,size_t size){
 const char *slash=strrchr(config_path,'/');
 snprintf(path,size,"%.*s/wallpaper.rgb",slash?(int)(slash-config_path):1,slash?config_path:".");
}
static int wallpaper_load(void){char path[640];FILE *f;uint16_t *raw,*b1,*b2;int b1dim=35+glass_blur_pct/4,b2dim=50+glass_blur_pct/4;
 wallpaper_path(path,sizeof path);f=fopen(path,"rb");if(!f)return 0;
 raw=malloc((size_t)W*H*2);b1=glass_blur_pct?malloc((size_t)W*H*2):NULL;b2=glass_blur_pct?malloc((size_t)W*H*2):NULL;
 if(!raw||(glass_blur_pct&&(!b1||!b2))){free(raw);free(b1);free(b2);fclose(f);return 0;}
 if(fread(raw,1,(size_t)W*H*2,f)!=(size_t)(W*H*2)||fgetc(f)!=EOF||ferror(f)){free(raw);free(b1);free(b2);fclose(f);return 0;}
 fclose(f);
 if(b1dim>85)b1dim=85;if(b2dim>85)b2dim=85;
 if(glass_blur_pct){
 wallpaper_blur_pass(raw,b1,2+glass_blur_pct/50,b1dim);
 wallpaper_blur_pass(b1,b2,3+glass_blur_pct/40,b2dim);
 }
 wallpaper_dim(raw,wallpaper_dim_pct);
 wallpaper_release();
 wallpaper=raw;wallpaper_blur1=b1;wallpaper_blur2=b2;
 wallpaper_hash=content_hash((const unsigned char*)wallpaper,(size_t)W*H*2);
 return 1;
}
#ifndef FRACTURE_RENDER_ONLY
static unsigned char *mapped;
static size_t mapped_size;
static int fb=-1,input=-1,gpio=-1,light=-1,listener=-1,lockfd=-1,old_light=-1;
static pid_t audio_pid=-1,chime_pid=-1;
static char audio_token[33];
static struct fb_fix_screeninfo fix;
static struct fb_var_screeninfo var;
static volatile sig_atomic_t running=1;
#endif
static int menu=0,selected=0,alert=0,touch_down=0,touch_held=0;
static int horizon_menu_active=0;
static uint16_t horizon_menu_ink,horizon_menu_fill;
static int cpu=-1,ram=-1,disk_usage=-1,cpu_temp=-1000,temp_pc=0,net_down=-1,net_up=-1,dirty=1,frame_count=0;
static double timer_end=0,watch_start=0,watch_elapsed=0,stats_at=0,temp_at=0,menu_activity=0,touch_at=0,tap_due=0,power_due=0;
static unsigned int last_button=0;
static time_t wall_override=0;
static unsigned int wall_override_usec=0;


/* Five-column fallback glyphs, available if the UI atlas is missing. */
static const unsigned char font[][5]={
 {0x3e,0x51,0x49,0x45,0x3e},{0,0x42,0x7f,0x40,0},{0x42,0x61,0x51,0x49,0x46},{0x21,0x41,0x45,0x4b,0x31},{0x18,0x14,0x12,0x7f,0x10},
 {0x27,0x45,0x45,0x45,0x39},{0x3c,0x4a,0x49,0x49,0x30},{1,0x71,9,5,3},{0x36,0x49,0x49,0x49,0x36},{6,0x49,0x49,0x29,0x1e},
 {0x7e,0x11,0x11,0x11,0x7e},{0x7f,0x49,0x49,0x49,0x36},{0x3e,0x41,0x41,0x41,0x22},{0x7f,0x41,0x41,0x22,0x1c},{0x7f,0x49,0x49,0x49,0x41},
 {0x7f,9,9,9,1},{0x3e,0x41,0x49,0x49,0x7a},{0x7f,8,8,8,0x7f},{0,0x41,0x7f,0x41,0},{0x20,0x40,0x41,0x3f,1},
 {0x7f,8,0x14,0x22,0x41},{0x7f,0x40,0x40,0x40,0x40},{0x7f,2,0xc,2,0x7f},{0x7f,4,8,0x10,0x7f},{0x3e,0x41,0x41,0x41,0x3e},
 {0x7f,9,9,9,6},{0x3e,0x41,0x51,0x21,0x5e},{0x7f,9,0x19,0x29,0x46},{0x46,0x49,0x49,0x49,0x31},{1,1,0x7f,1,1},
 {0x3f,0x40,0x40,0x40,0x3f},{0x1f,0x20,0x40,0x20,0x1f},{0x3f,0x40,0x38,0x40,0x3f},{0x63,0x14,8,0x14,0x63},{7,8,0x70,8,7},{0x61,0x51,0x49,0x45,0x43}};
static unsigned long content_hash(const unsigned char *p,size_t n){unsigned long h=2166136261UL;size_t i;for(i=0;i<n;i++)h=((h^p[i])*16777619UL)&0xffffffffUL;return h;}
#ifdef FRACTURE_RENDER_ONLY
static double preview_mono=1000;
static double mono(void){return preview_mono;}
#else
static double mono(void){struct timespec t;
#ifdef __arm__
 if(syscall(__NR_clock_gettime,1,&t))return 0;
#else
 if(clock_gettime(CLOCK_MONOTONIC,&t))return 0;
#endif
 return t.tv_sec+t.tv_nsec/1e9;}
#endif
static uint16_t rgb(int r,int g,int b){return (uint16_t)(((r>>3)<<11)|((g>>2)<<5)|(b>>3));}
/* Round a weighted RGB565 channel divided by 255. Its weighted sum
 * is at most 63*255, so these shifts give the same result as division. */
static unsigned int blend_channel(unsigned int weighted){
 unsigned int biased=weighted+128;
 return (biased+(biased>>8))>>8;
}

static void rect(int x,int y,int width,int height,uint16_t color){int i,j;
 for(j=y;j<y+height && j<H;j++)for(i=x;i<x+width && i<W;i++)if(i>=0 && j>=0)pixels[j*W+i]=color;}
static int wallpaper_depth(void){
 if(menu==0)return 0;
 if(menu==1||menu==24||menu==11||menu==12||menu==20||menu==25)return 1;
 return 2;
}
static void wallpaper_bg(uint16_t bg){
 if(!wallpaper){rect(0,0,W,H,bg);return;}
 {int d=wallpaper_depth();uint16_t *src=d==0?wallpaper:(d==1&&wallpaper_blur1?wallpaper_blur1:(wallpaper_blur2?wallpaper_blur2:wallpaper));
 memcpy(pixels,src,sizeof pixels);}
}


#include "ui.h"
static void text(int x,int y,const char *s,int scale,uint16_t color){int i,j,k;
 if(ui_font){ui_text(x,y,s,scale,color);return;}
 for(;*s;s++,x+=6*scale){unsigned char c=(unsigned char)*s;const unsigned char *g=NULL;
 if(c>='a'&&c<='z')c-=32;
 if(c>='0'&&c<='9')g=font[c-'0'];else if(c>='A'&&c<='Z')g=font[c-'A'+10];
 if(g){for(i=0;i<5;i++)for(j=0;j<7;j++)if(g[i]&(1<<j))rect(x+i*scale,y+j*scale,scale,scale,color);}
 else if(c==':'){rect(x+2*scale,y+2*scale,scale,scale,color);rect(x+2*scale,y+5*scale,scale,scale,color);}
 else if(c=='-'||c=='+'){rect(x,y+3*scale,5*scale,scale,color);if(c=='+')rect(x+2*scale,y+scale,scale,5*scale,color);}
 else if(c=='/'){for(k=0;k<5;k++)rect(x+k*scale,y+(5-k)*scale,scale,scale,color);}
 else if(c=='.')rect(x+scale,y+6*scale,scale,scale,color);
 else if(c=='%'){rect(x,y,scale,scale,color);rect(x+4*scale,y+6*scale,scale,scale,color);for(k=0;k<5;k++)rect(x+k*scale,y+(5-k)*scale,scale,scale,color);}
 }}
static void center(int y,const char *s,int scale,uint16_t color){text(ui_font?(W-ui_width(s,scale))/2:(W-(int)strlen(s)*6*scale+scale)/2,y,s,scale,color);}
static void text_fit(int x,int y,const char *s,int width,int scale,uint16_t color){char out[160];size_t n;snprintf(out,sizeof out,"%s",s);if(ui_font){while(scale>1&&ui_width(out,scale)>width)scale--;n=strlen(out);while(n&&ui_width(out,scale)>width)out[--n]=0;if(n<strlen(s)&&n>2){out[n-1]='.';out[n-2]='.';}}else{n=strlen(out);while(n&&(int)n*6*scale>width)out[--n]=0;}text(x,y,out,scale,color);}

static int effective_profile(void);
static void clock_label(char *out,size_t size,const struct tm *clock){
 if(cfg.clock_format==12){
  int hour=clock->tm_hour%12;
  snprintf(out,size,"%d:%02d %s",hour?hour:12,clock->tm_min,clock->tm_hour<12?"AM":"PM");
 }else strftime(out,size,"%H:%M",clock);
}
static void clock_background(uint16_t bg,int height){
 if(!menu&&effective_profile()==2){rect(0,0,W,H,bg);return;}
 wallpaper_bg(bg);
 if(!menu&&wallpaper&&cfg.wallpaper_contrast)rounded(2,1,W-4,height-2,15,bg);
}
#include "themes.h"
static int menu_backdrop_active(void){return wallpaper||(menu&&horizon_menu_active);}
static uint16_t menu_backdrop_panel(uint16_t dark){
 return menu&&horizon_menu_active&&appearance_day?theme_color(theme.background):dark;
}
static uint16_t menu_accent(void){
 return menu&&horizon_menu_active?horizon_menu_ink:theme_color(theme.accent);
}
static uint16_t menu_selection(void){
 return menu&&horizon_menu_active?horizon_menu_fill:theme_color(theme.surface);
}
#include "faces.h"
static void localtime_at(struct tm *out,time_t epoch){time_t t=epoch+cfg.offset*60;struct tm *v=gmtime(&t);if(v)*out=*v;else memset(out,0,sizeof *out);}
static void localtime_now(struct tm *out){localtime_at(out,wall_override?wall_override:time(NULL));}
/* Quiet hours use the TomTom's configured local offset, including offline. */
static int quiet_schedule_active(const struct tm *clock){
 int minute=clock->tm_hour*60+clock->tm_min;
 if(!cfg.quiet_mode||clock->tm_year<120||cfg.quiet_start==cfg.quiet_end)return 0;
 if(cfg.quiet_start<cfg.quiet_end)return minute>=cfg.quiet_start&&minute<cfg.quiet_end;
 return minute>=cfg.quiet_start||minute<cfg.quiet_end;
}
static int effective_profile(void){
 struct tm clock;
 if(cfg.quiet_mode!=2)return cfg.profile;
 localtime_now(&clock);
 return quiet_schedule_active(&clock)?2:cfg.profile;
}
static int notifications_muted(void){
 struct tm clock;
 if(cfg.muted||cfg.profile==2)return 1;
 if(!cfg.quiet_mode)return 0;
 localtime_now(&clock);
 return quiet_schedule_active(&clock);
}
static void set_profile(int profile){
 if(cfg.profile!=2)cfg.previous_profile=cfg.profile;
 cfg.profile=profile;
}
static int save(void){char tmp[512];FILE *f;int ok;
 if(strlen(config_path)>470)return -1;snprintf(tmp,sizeof tmp,"%s.new",config_path);
 f=fopen(tmp,"w");if(!f)return -1;
 fprintf(f,"version=1\noffset=%d\nbrightness=%d\nprofile=%d\ntheme=%d\nalarm_hour=%d\nalarm_minute=%d\nlast_alarm_day=%d\nface=%s\ntheme_name=%s\nhold_indicator=%d\n",cfg.offset,cfg.brightness,cfg.profile,cfg.theme,cfg.alarm_hour,cfg.alarm_minute,cfg.last_alarm_day,cfg.face,cfg.theme_name,cfg.hold_indicator);
 fprintf(f,"telemetry=%d\nweather=%d\nnotifications=%d\nmedia=%d\nappearance=%d\n",cfg.telemetry,cfg.weather,cfg.notifications,cfg.media,cfg.appearance);
 fprintf(f,"quiet_mode=%d\nquiet_start=%d\nquiet_end=%d\nmuted=%d\nbedside_brightness=%d\nprevious_profile=%d\nwallpaper_contrast=%d\n",cfg.quiet_mode,cfg.quiet_start,cfg.quiet_end,cfg.muted,cfg.bedside_brightness,cfg.previous_profile,cfg.wallpaper_contrast);
 fprintf(f,"clock_format=%d\nquiet_action=%d\n",cfg.clock_format,cfg.quiet_mode?cfg.quiet_mode:cfg.quiet_action);
 fprintf(f,"wallpaper_dim=%d\nwallpaper_blur=%d\n",wallpaper_dim_pct,glass_blur_pct);
 fprintf(f,"notice_seconds=%d\nmenu_timeout=%d\n",cfg.notice_seconds,cfg.menu_timeout);
 fprintf(f,"dynamic_brightness=%d\n",cfg.dynamic_brightness);
 ok=fflush(f)==0 && fsync(fileno(f))==0;if(fclose(f))ok=0;
 if(!ok || rename(tmp,config_path)){unlink(tmp);return -1;}return 0;}
static void load(void){char line[128],key[40];int n;FILE *f=fopen(config_path,"r");if(!f)return;
 while(fgets(line,sizeof line,f)){if(!strncmp(line,"theme_name=",11)){char id[32];if(sscanf(line+11,"%31s",id)==1&&theme_id(id))strcpy(cfg.theme_name,id);continue;}if(!strncmp(line,"face=",5)){char id[32];if(sscanf(line+5,"%31s",id)==1&&identifier(id))strcpy(cfg.face,id);continue;}if(sscanf(line,"%39[^=]=%d",key,&n)==2){
 if(!strcmp(key,"offset")&&n>=-720&&n<=840)cfg.offset=n;
 else if(!strcmp(key,"brightness")&&n>=1&&n<=100)cfg.brightness=n;
 else if(!strcmp(key,"dynamic_brightness")&&n>=0&&n<=1)cfg.dynamic_brightness=n;
 else if(!strcmp(key,"profile")&&n>=0&&n<3)cfg.profile=n;
 else if(!strcmp(key,"theme")&&n>=0&&n<3){cfg.theme=n;strcpy(cfg.theme_name,themes[n]);}
 else if(!strcmp(key,"alarm_hour")&&n>=-1&&n<24)cfg.alarm_hour=n;
 else if(!strcmp(key,"alarm_minute")&&n>=0&&n<60)cfg.alarm_minute=n;
 else if(!strcmp(key,"hold_indicator")&&n>=0&&n<=1)cfg.hold_indicator=n;
 else if(!strcmp(key,"telemetry")&&n>=0&&n<=1)cfg.telemetry=n;
 else if(!strcmp(key,"weather")&&n>=0&&n<=2)cfg.weather=n;
 else if(!strcmp(key,"notifications")&&n>=0&&n<=1)cfg.notifications=n;
 else if(!strcmp(key,"media")&&n>=0&&n<=1)cfg.media=n;
 else if(!strcmp(key,"appearance")&&n>=0&&n<=2)cfg.appearance=n;
 else if(!strcmp(key,"notice_seconds")&&n>=1&&n<=120)cfg.notice_seconds=n;
 else if(!strcmp(key,"menu_timeout")&&n>=0&&n<=600)cfg.menu_timeout=n;
 else if(!strcmp(key,"clock_format")&&(n==0||n==12||n==24))cfg.clock_format=n;
 else if(!strcmp(key,"quiet_mode")&&n>=0&&n<=2)cfg.quiet_mode=n;
 else if(!strcmp(key,"quiet_action")&&n>=1&&n<=2)cfg.quiet_action=n;
 else if(!strcmp(key,"quiet_start")&&n>=0&&n<=1439)cfg.quiet_start=n;
 else if(!strcmp(key,"quiet_end")&&n>=0&&n<=1439)cfg.quiet_end=n;
 else if(!strcmp(key,"muted")&&n>=0&&n<=1)cfg.muted=n;
 else if(!strcmp(key,"bedside_brightness")&&n>=1&&n<=100)cfg.bedside_brightness=n;
 else if(!strcmp(key,"previous_profile")&&n>=0&&n<=1)cfg.previous_profile=n;
 else if(!strcmp(key,"wallpaper_contrast")&&n>=0&&n<=1)cfg.wallpaper_contrast=n;
 else if(!strcmp(key,"wallpaper_dim")&&n>=20&&n<=120)wallpaper_dim_pct=n;
 else if(!strcmp(key,"wallpaper_blur")&&n>=0&&n<=100)glass_blur_pct=n;
 else if(!strcmp(key,"last_alarm_day"))cfg.last_alarm_day=n;}}
 fclose(f);if(cfg.quiet_mode)cfg.quiet_action=cfg.quiet_mode;}
#include "symbols.h"
/* Secondary text: theme files keep their muted colour, drawn a third of the way
 * toward the foreground so hints and unselected rows stay readable. */
static uint16_t theme_muted(void){
 uint16_t a=theme_color(theme.muted),b=theme_color(theme.foreground);
 return (uint16_t)(((((a>>11)*2+(b>>11))/3)<<11)|(((((a>>5)&63)*2+((b>>5)&63))/3)<<5)|(((a&31)*2+(b&31))/3));
}
#include "dashboard.h"
#include "weather.h"
#include "media.h"
#include "face_widgets.h"
#include "horizon.h"
#ifndef FRACTURE_RENDER_ONLY
static int brightness_target(void){
 struct tm clock;
 time_t epoch;
 unsigned int phase;
 if(effective_profile()==2) return cfg.bedside_brightness;
 if(!cfg.dynamic_brightness||!horizon_enabled()) return cfg.brightness;
 phase=horizon_clock(&clock,&epoch);
 return clock.tm_year>=120?horizon_backlight(cfg.brightness,horizon_timing(epoch,phase)):cfg.brightness;
}

static void brightness_apply(int force){
#ifdef __arm__
 static int last=-1;
 int level=brightness_target();
 if(light>=0&&(force||last!=level)){
  if(ioctl(light,IOW_BACKLIGHT_UPDATE,level)>=0) last=level;
  else last=-1;
 }
#else
 (void)force;
 (void)brightness_target();
#endif
}

static void brightness(void){brightness_apply(1);}

static int brightness_read(void){
#ifdef __arm__
 if(light>=0) return ioctl(light,IOR_BACKLIGHT_CURRENT,0);
#endif
 return -1;
}

#include "agenda.h"
#include "forecast.h"
#include "wallpaper_picker.h"
#include "mirror.h"
#include "gps.h"
#include "hub_settings.h"
#include "developer.h"
#include "navigation.h"
#include "power.h"
#include "startup.h"
static int horizon_menu_uses_scene(void){
 return menu&&menu!=PAGE_WALLPAPER&&menu!=PAGE_FACES&&menu!=PAGE_THEMES&&
        menu!=PAGE_PRESETS&&menu!=PAGE_STYLE_PREVIEW;
}
#else
static void power_draw(void){}
static int notice_overlay_allowed(void){return 1;}
#endif
static void render(void){char s[64];int height,horizon_face=!alert&&horizon_enabled();struct tm t;uint16_t bg,fg,muted,accent;
 unsigned int phase=0;
 time_t epoch=0;
 horizon_menu_active=0;
 if(horizon_face)phase=horizon_clock(&t,&epoch);
 else localtime_now(&t);
 appearance_apply(t.tm_hour);
#ifndef FRACTURE_RENDER_ONLY
 if(mirror_frame&&!alert){mirror_draw();power_draw();return;}
#endif
 if(horizon_face&&t.tm_year>=120&&!menu){horizon_draw(&t,phase,epoch);power_draw();return;}
 bg=theme_color(theme.background);fg=theme_color(theme.foreground);muted=theme_muted();accent=theme_color(theme.accent);
#ifndef FRACTURE_RENDER_ONLY
 if(horizon_face&&t.tm_year>=120&&horizon_menu_uses_scene())
  horizon_menu_active=horizon_menu_frame(bg,epoch,phase);
#endif
 if(!horizon_menu_active){
  if(effective_profile()==2&&!menu)rect(0,0,W,H,bg);
  else wallpaper_bg(bg);
 }
 if(alert){center(50,alert==2?"DAILY ALARM":"TIME IS UP",3,accent);center(130,"TAP TO DISMISS",2,fg);center(200,"SILENT VISUAL ALERT",1,muted);power_draw();return;}
#ifndef FRACTURE_RENDER_ONLY
 if(menu){navigation_draw();if(notice_live()&&notice_overlay_allowed())notice_draw(H-96);power_draw();return;}
#endif
#ifndef FRACTURE_RENDER_ONLY
 horizon_release();
#endif
 height=H-status_height();
 if(face_ready&&t.tm_year>=120){if(height==H)face_draw(&t);else face_draw_height(&t,height);}
 else if(t.tm_year<120){clock_background(bg,height);center(65,"SET TIME",4,accent);center(120,"CONNECT HUB OR USE CLI",1,fg);}
 else{clock_background(bg,height);clock_label(s,sizeof s,&t);center(60,s,5,fg);strftime(s,sizeof s,"%a %d %b",&t);center(125,s,2,muted);}
 if(face_ready)face_widgets_draw(height);if(height<H)status_draw(height);if(!strcmp(cfg.face,"neon")&&!face.studio_layout)dashboard_chrome();power_draw();}
#ifndef FRACTURE_RENDER_ONLY
#include "home_model.h"
static int ppm(const char *path){FILE *f=fopen(path,"wb");int i;if(!f)return -1;fprintf(f,"P6\n320 240\n255\n");for(i=0;i<W*H;i++){unsigned char v[3];v[0]=((pixels[i]>>11)&31)*255/31;v[1]=((pixels[i]>>5)&63)*255/63;v[2]=(pixels[i]&31)*255/31;fwrite(v,1,3,f);}return fclose(f);}
static void present(void){int y;if(!mapped)return;
 /* Small full-frame copies on actual redraws avoid stale dirty-row assumptions
  * when the legacy framebuffer is touched by a diagnostic/console client.
  * No idle frame loop, and no second 150 KB shadow framebuffer is needed. */
 if(fix.line_length==W*2&&var.xoffset==0)memcpy(mapped+var.yoffset*fix.line_length,pixels,sizeof pixels);
 else for(y=0;y<H;y++)memcpy(mapped+(y+var.yoffset)*fix.line_length+var.xoffset*2,pixels+y*W,W*2);frame_count++;}

static int integer(const char *s,int lo,int hi,int *value){char *end;long n;errno=0;n=strtol(s,&end,10);if(errno||end==s||*end||n<lo||n>hi)return 0;*value=(int)n;return 1;}
static int audio_read_all(int fd,unsigned char *data,size_t length){ssize_t n;while(length){n=read(fd,data,length);if(n<0&&errno==EINTR)continue;if(n<=0)return 0;data+=n;length-=(size_t)n;}return 1;}
static int audio_write_all(int fd,const unsigned char *data,size_t length){ssize_t n;while(length){n=write(fd,data,length);if(n<0&&errno==EINTR)continue;if(n<=0)return 0;data+=n;length-=(size_t)n;}return 1;}
static unsigned int audio_u32(const unsigned char *p){return ((unsigned int)p[0]<<24)|((unsigned int)p[1]<<16)|((unsigned int)p[2]<<8)|p[3];}
static int audio_peer_allowed(unsigned int address,int raw){
 return raw?address==0x7f000001U:(address&0xffffff00U)==0xc0a86500U;
}
static struct timeval audio_receive_timeout(int raw){
 struct timeval timeout={0,500000};
 /* Raw USB multiplexing may pause delivery while other streams progress. */
 if(raw){timeout.tv_sec=2;timeout.tv_usec=0;}
 return timeout;
}
static void audio_worker(int ready_fd,int raw){
 int dsp=-1,server=-1,client,rate=16000,format=AFMT_S16_LE,channels=2,fd,i,flags,rcvbuf=4096,reuse=1;
 long maxfd=sysconf(_SC_OPEN_MAX);struct sockaddr_in addr,peer;unsigned char header[16],pcm[640],output[1280],token[32];socklen_t peerlen;struct timeval timeout=audio_receive_timeout(raw);
 signal(SIGTERM,SIG_DFL);signal(SIGINT,SIG_DFL);signal(SIGPIPE,SIG_IGN);
 if(maxfd<0||maxfd>4096)maxfd=4096;for(fd=3;fd<maxfd;fd++)if(fd!=ready_fd)close(fd);
 dsp=open("/dev/dsp",O_WRONLY|O_NONBLOCK);
 if(dsp<0||ioctl(dsp,SNDCTL_DSP_SPEED,&rate)<0||rate!=16000||
    ioctl(dsp,SNDCTL_DSP_SETFMT,&format)<0||format!=AFMT_S16_LE||
    ioctl(dsp,SNDCTL_DSP_CHANNELS,&channels)<0||channels!=2)goto fail;
 flags=fcntl(dsp,F_GETFL,0);if(flags<0||fcntl(dsp,F_SETFL,flags&~O_NONBLOCK)<0)goto fail;
 server=socket(AF_INET,SOCK_STREAM,0);if(server<0)goto fail;
 setsockopt(server,SOL_SOCKET,SO_REUSEADDR,&reuse,sizeof reuse);
 memset(&addr,0,sizeof addr);addr.sin_family=AF_INET;addr.sin_addr.s_addr=htonl(INADDR_ANY);addr.sin_port=htons(18745);
 if(bind(server,(struct sockaddr*)&addr,sizeof addr)||listen(server,1))goto fail;
 if(!audio_write_all(ready_fd,(const unsigned char*)"OKAY",4))goto fail;close(ready_fd);
 for(;;){
  client=accept(server,NULL,NULL);if(client<0){if(errno==EINTR)continue;break;}
  peerlen=sizeof peer;if(getpeername(client,(struct sockaddr*)&peer,&peerlen)||peer.sin_family!=AF_INET||!audio_peer_allowed(ntohl(peer.sin_addr.s_addr),raw)){close(client);continue;}
  setsockopt(client,SOL_SOCKET,SO_RCVBUF,&rcvbuf,sizeof rcvbuf);
  setsockopt(client,SOL_SOCKET,SO_RCVTIMEO,&timeout,sizeof timeout);
  if(!audio_read_all(client,token,sizeof token)||memcmp(token,audio_token,sizeof token)){close(client);continue;}
  if(!audio_write_all(client,(const unsigned char*)"OKAY",4)){close(client);continue;}
  {unsigned int expected=0;
  for(;;){
   if(!audio_read_all(client,header,sizeof header)||memcmp(header,"FRA1",4))break;
   if(audio_u32(header+4)!=expected++)break;
   if(!audio_read_all(client,pcm,sizeof pcm))break;
   for(i=0;i<(int)sizeof pcm;i+=2){output[i*2]=pcm[i];output[i*2+1]=pcm[i+1];output[i*2+2]=pcm[i];output[i*2+3]=pcm[i+1];}
   if(!audio_write_all(dsp,output,sizeof output))break;
  }}
  close(client);ioctl(dsp,SNDCTL_DSP_RESET,0);
  close(server);close(dsp);_exit(0);
 }
 close(server);close(dsp);_exit(0);
fail:
 if(ready_fd>=0){write(ready_fd,"ERR!",4);close(ready_fd);}
 if(server>=0)close(server);if(dsp>=0)close(dsp);_exit(1);
}
static void reap_child(pid_t *child){
 if(*child>0){pid_t result=waitpid(*child,NULL,WNOHANG);if(result==*child||(result<0&&errno==ECHILD))*child=-1;}
}
static void audio_reap(void){reap_child(&audio_pid);reap_child(&chime_pid);}
static void audio_stop(void){if(audio_pid>0){kill(audio_pid,SIGTERM);while(waitpid(audio_pid,NULL,0)<0&&errno==EINTR){}audio_pid=-1;}memset(audio_token,0,sizeof audio_token);}
static int audio_start(const char *token,int raw){
 int ready[2],i;pid_t child;unsigned char reply[4];size_t used=0;ssize_t n;
 if(!token||strlen(token)!=32)return 0;for(i=0;i<32;i++)if(!((token[i]>='0'&&token[i]<='9')||(token[i]>='a'&&token[i]<='f')))return 0;
 audio_reap();if(alert)return 0;if(audio_pid>0)audio_stop();if(pipe(ready))return 0;
 memcpy(audio_token,token,32);audio_token[32]=0;
 child=fork();if(child<0){close(ready[0]);close(ready[1]);memset(audio_token,0,sizeof audio_token);return 0;}
 if(!child){close(ready[0]);audio_worker(ready[1],raw);_exit(1);}
 close(ready[1]);while(used<sizeof reply){n=read(ready[0],reply+used,sizeof reply-used);if(n<0&&errno==EINTR)continue;if(n<=0)break;used+=(size_t)n;}close(ready[0]);
 memset(audio_token,0,sizeof audio_token);
 if(used!=sizeof reply||memcmp(reply,"OKAY",4)){while(waitpid(child,NULL,0)<0&&errno==EINTR){}return 0;}
 audio_pid=child;return 1;
}
/* Best effort audio feedback. The card is independent of the sound device. */
static void notice_chime(void){
 pid_t child;
 audio_reap();
 if(audio_pid>0||chime_pid>0||alert||!notice_live())return;
 child=fork();
 if(child==0){
  int dsp=open("/dev/dsp",O_WRONLY|O_NONBLOCK),rate=16000,format=AFMT_S16_LE,channels=2,i;
  if(dsp>=0){
   if(ioctl(dsp,SNDCTL_DSP_SPEED,&rate)>=0&&ioctl(dsp,SNDCTL_DSP_SETFMT,&format)>=0&&ioctl(dsp,SNDCTL_DSP_CHANNELS,&channels)>=0){
    short samples[640];
    for(i=0;i<320;i++){
     short sample=(short)(((i*11)%16<8?2800:-2800)*(320-i)/320);
     samples[i*2]=samples[i*2+1]=sample;
    }
    if(write(dsp,samples,sizeof samples)==sizeof samples){
     for(i=0;i<320;i++){
      short sample=(short)(((i*17)%16<8?3200:-3200)*(320-i)/320);
      samples[i*2]=samples[i*2+1]=sample;
     }
     (void)write(dsp,samples,sizeof samples);
    }
   }
   close(dsp);
  }
  _exit(0);
 }
 if(child>0)chime_pid=child;
}

static const char *notice_push(const char *options,char *payload){
 int seconds,sound,i,used=0;
 char id[17],app[81],title[81],body[81],*part[3];
 const char *icon=NULL;
 if(!options||!payload||sscanf(options,"%d,%d,%16[0-9a-f]%n",&seconds,&sound,id,&used)!=3||
    seconds<0||seconds>120||sound<0||sound>1||!notice_valid_id(id))return NULL;
 if(options[used]){
  if(options[used]!=','||!notice_valid_id(options+used+1))return NULL;
  icon=options+used+1;
 }
 part[0]=payload;
 for(i=1;i<3;i++){
  part[i]=strchr(part[i-1],',');
  if(!part[i])return NULL;
  *part[i]++=0;
 }
 if(!decode_text(part[0],app,sizeof app)||!decode_text(part[1],title,sizeof title)||
    !decode_text(part[2],body,sizeof body))return NULL;
 if(!cfg.notifications)return "disabled on device";
 if(notifications_muted())return "muted on device";
 notice_clear();
 strcpy(notice_id,id);
 strcpy(notice_app,app);strcpy(notice_title,title);strcpy(notice_body,body);
 notice_arm(seconds?seconds:cfg.notice_seconds);
 if(sound)notice_chime();
 dirty=1;
 if(icon&&!notice_icon_attach(icon))return "OK art-miss";
 return "OK";
}
static void command(char *line,char *reply,size_t cap){char *name,*a,*b,*extra;int n,m,i;Settings old=cfg;struct tm t;
 name=strtok(line," \r\n");a=strtok(NULL," \r\n");b=strtok(NULL," \r\n");extra=strtok(NULL," \r\n");snprintf(reply,cap,"ERR invalid command\n");if(!name||extra)return;
 if(!strcmp(name,"notice-push")){
  const char *result=notice_push(a,b);
  if(result)snprintf(reply,cap,"%s\n",result);
  return;
 }
 if(!strcmp(name,"agenda-remind")){
  int result=agenda_remind(a,b);
  if(result){dirty=1;snprintf(reply,cap,result==2?"BUSY\n":"OK\n");}
  return;
 }
 if(weather_command(name,a,b)||media_command(name,a,b)||agenda_command(name,a)){dirty=1;snprintf(reply,cap,"OK\n");return;}
 if(!strcmp(name,"status")&&!a){localtime_now(&t);for(i=0;i<FACE_WIDGET_COUNT;i++){if(face.widgets[i].kind==1){battery_refresh();break;}}snprintf(reply,cap,"{\"version\":\"%s\",\"profile\":\"%s\",\"theme\":\"%s\",\"face\":\"%s\",\"face_loaded\":%s,\"brightness\":%d,\"dynamic_brightness\":%s,\"backlight\":%d,\"offset\":%d,\"alarm_hour\":%d,\"alarm_minute\":%d,\"timer_seconds\":%d,\"menu\":%d,\"selection\":%d,\"frames\":%d,\"time_valid\":%s,\"hold_live\":%s,\"power_down\":%d,\"stopwatch_seconds\":%d,\"stopwatch_running\":%s,\"media_view\":%s,\"media_art_loaded\":%d,\"media_seq\":%u,\"media_action\":\"%s\",\"media_arg\":%d,\"media_pending\":%s}\n",FRACTURE_VERSION,profiles[effective_profile()],cfg.theme_name,cfg.face,face_ready?"true":"false",cfg.brightness,cfg.dynamic_brightness?"true":"false",brightness_read(),cfg.offset,cfg.alarm_hour,cfg.alarm_minute,timer_end>mono()?(int)(timer_end-mono()):0,menu,selected,frame_count,t.tm_year>=120?"true":"false",power_regs?"true":"false",power_down,(int)(watch_elapsed+(watch_start?mono()-watch_start:0)),watch_start?"true":"false",menu==PAGE_PLAYER||menu==PAGE_MEDIA_MORE||menu==PAGE_LYRICS||(menu==PAGE_EDIT&&edit_parent==PAGE_PLAYER)?"true":"false",media_art_loaded,media_sequence,media_action,media_argument,media_sequence!=media_ack&&mono()-media_action_at<10?"true":"false");
 {size_t used=strlen(reply);if(used>=2){snprintf(reply+used-2,cap-used+2,",\"telemetry\":%d,\"weather\":%d,\"notifications\":%d,\"media_enabled\":%d,\"appearance\":%d,\"cpu\":%d,\"ram\":%d,\"disk\":%d,\"traffic\":%d,\"weather_live\":%s,\"weather_code\":%d,\"temperature_tenths\":%d,\"weather_unusual\":%s,\"weather_visible\":%s,\"cpu_temp_tenths\":%d,\"cpu_temp_pc\":%s,\"notification_seconds\":%d,\"menu_timeout\":%d,\"notification_active\":%s,\"lyrics_view\":%s,\"lyrics_page\":%d,\"weather_view\":%s,\"agenda_view\":%s,\"lyrics_index\":%d,\"lyrics_buffer\":%d,\"forecast_saved_at\":%ld,\"horizon_solar_supported\":true,\"usb_menu_supported\":true,\"horizon_solar_cached\":%s}\n",cfg.telemetry,cfg.weather,cfg.notifications,cfg.media,cfg.appearance,metrics_live()?cpu:-1,metrics_live()?ram:-1,metrics_live()?disk_usage:-1,metrics_live()?(net_up>net_down?net_up:net_down):-1,weather_live()?"true":"false",weather_code,weather_temp,weather_unusual?"true":"false",weather_visible()?"true":"false",temperature_live()?cpu_temp:-1000,temp_pc?"true":"false",cfg.notice_seconds,cfg.menu_timeout,notice_live()?"true":"false",menu==PAGE_LYRICS?"true":"false",lyrics_page,weather_page(menu)?"true":"false",menu==PAGE_AGENDA?"true":"false",lyrics_index,lyrics_window?lyrics_window->count:0,forecast_saved,horizon_solar_count?"true":"false");used=strlen(reply);if(used>=2)snprintf(reply+used-2,cap-used+2,",\"audio_active\":%s,\"audio_blocked\":%s,\"wallpaper_active\":%s}\n",audio_pid>0?"true":"false",alert?"true":"false",wallpaper?"true":"false");used=strlen(reply);
 if(used>=2)snprintf(reply+used-2,cap-used+2,",\"configured_profile\":\"%s\",\"quiet_mode\":%d,\"quiet_action\":%d,\"quiet_start\":%d,\"quiet_end\":%d,\"muted\":%d,\"notifications_muted\":%s,\"bedside_brightness\":%d,\"weather_warning\":%d,\"weather_ahead\":%d,\"wallpaper_contrast\":%d,\"clock_format\":%d,\"notice_attach\":true,\"notice_push\":true,\"notice_icon_cache\":true,\"lyrics_generation\":%u,\"wallpaper_picker\":%s,\"wallpaper_request\":\"%s\",\"wallpaper_seq\":%u,\"wallpaper_gallery\":%u,\"wallpaper_hash\":%lu,\"mirror_remote\":true,\"mirror_view\":%s,\"mirror_active\":%s,\"hub_settings_view\":%s,\"hub_settings_seq\":%u,\"hub_settings_field\":%d,\"hub_settings_value\":%d,\"battery_state\":%d,\"link_live\":%s}\n",profiles[cfg.profile],cfg.quiet_mode,cfg.quiet_action,cfg.quiet_start,cfg.quiet_end,cfg.muted,notifications_muted()?"true":"false",cfg.bedside_brightness,weather_live()?weather_warning:0,weather_ahead,cfg.wallpaper_contrast,cfg.clock_format,lyrics_generation,menu==PAGE_WALLPAPER&&!wallpaper_options_ready?"true":"false",wallpaper_request,wallpaper_sequence,menu==PAGE_WALLPAPER&&!wallpaper_gallery?wallpaper_gallery_generation:0,wallpaper_hash,!alert?"true":"false",mirror_frame?"true":"false",hub_settings_open()?"true":"false",hub_pending,hub_pending_field,hub_pending_value,battery_state,link_live()?"true":"false");}}return;}
 if(!strcmp(name,"hub-settings")&&a&&!b){
  if(hub_settings_state(a))snprintf(reply,cap,"OK\n");
  return;
 }
 if(!strcmp(name,"lyrics-clear")&&!a){
  lyrics_reset("Lyrics lookup is off");dirty=1;snprintf(reply,cap,"OK\n");return;
 }
 if(!strcmp(name,"mirror-start")&&a&&(!b||!strcmp(b,"ack")||!strcmp(b,"rgb332")||!strcmp(b,"raw")||!strcmp(b,"raw-ack")||!strcmp(b,"raw-rgb332"))){
  int raw=b&&!strncmp(b,"raw",3);
  int compact=b&&(!strcmp(b,"rgb332")||!strcmp(b,"raw-rgb332"));
  int ack=b&&strcmp(b,"raw")!=0;
  int port=!alert?mirror_start(a,ack,compact,raw):0;
  memset(a,0,strlen(a));
  if(port)snprintf(reply,cap,"%d\n",port);
  else snprintf(reply,cap,"ERR mirror unavailable\n");
  return;
 }
 if(!strcmp(name,"audio-start")&&a&&(!b||!strcmp(b,"raw"))){if(audio_start(a,b!=NULL)){memset(a,0,32);snprintf(reply,cap,"OK\n");}else{memset(a,0,strlen(a));snprintf(reply,cap,"ERR audio unavailable or preempted\n");}return;}
 if(!strcmp(name,"audio-stop")&&!a){audio_stop();snprintf(reply,cap,"OK\n");return;}
 if(!strcmp(name,"forecast-reload")&&!a){forecast_header();if(weather_page(menu))forecast_load();dirty=1;snprintf(reply,cap,"OK\n");return;}
 if(!strcmp(name,"wallpaper-options")&&a&&!b){
  if(menu==PAGE_WALLPAPER&&!wallpaper_options_ready&&wallpaper_read_options(a,NULL)){
   dirty=1;snprintf(reply,cap,"OK\n");
  }
  return;
 }
 if(!strcmp(name,"wallpaper-gallery")&&a&&b){
  unsigned int generation;char tail;
  if(menu==PAGE_WALLPAPER&&sscanf(a,"%u%c",&generation,&tail)==1&&generation==wallpaper_gallery_generation){
   FILE *f=fopen(WALLPAPER_GALLERY_PATH,"rb");
   if(f){
    if(wallpaper_read_options(b,f)){
     if(selected>=4+wallpaper_option_count)selected=0;
     dirty=1;snprintf(reply,cap,"OK\n");
    }
    fclose(f);
   }
  }
  unlink(WALLPAPER_GALLERY_PATH);
  return;
 }
 if(!strcmp(name,"wallpaper-result")&&a&&b){
  unsigned int sequence;char tail;
  if(sscanf(a,"%u%c",&sequence,&tail)==1&&sequence==wallpaper_sequence&&wallpaper_request[0]&&
     decode_text(b,wallpaper_result,sizeof wallpaper_result)){
   wallpaper_request[0]=0;dirty=1;snprintf(reply,cap,"OK\n");
  }
  return;
 }
 if(!strcmp(name,"wallpaper")&&a&&!b){if(!strcmp(a,"load")){if(!wallpaper_load()){snprintf(reply,cap,"ERR wallpaper could not be loaded\n");return;}dirty=1;snprintf(reply,cap,"OK\n");}else if(!strcmp(a,"clear")){char path[640];wallpaper_path(path,sizeof path);if(unlink(path)&&errno!=ENOENT){snprintf(reply,cap,"ERR wallpaper could not be removed\n");return;}wallpaper_release();dirty=1;snprintf(reply,cap,"OK\n");}else snprintf(reply,cap,"ERR bad wallpaper arg\n");return;}
 if(!strcmp(name,"wallpaper-style")&&a&&!b){
  int dim,blur,old_dim=wallpaper_dim_pct,old_blur=glass_blur_pct;
  char extra;
  if(sscanf(a,"%d,%d%c",&dim,&blur,&extra)!=2||dim<20||dim>120||blur<0||blur>100)return;
  if(dim!=old_dim||blur!=old_blur){
   wallpaper_dim_pct=dim;glass_blur_pct=blur;
   if((wallpaper&&!wallpaper_load())||save()){
    wallpaper_dim_pct=old_dim;glass_blur_pct=old_blur;if(wallpaper)wallpaper_load();
    snprintf(reply,cap,"ERR wallpaper style could not be saved\n");return;
   }
   dirty=1;
  }
  snprintf(reply,cap,"OK\n");return;
 }
 if(!strcmp(name,"notice-chime")&&!a){
  notice_chime();snprintf(reply,cap,"OK\n");return;
 }
 if(!strcmp(name,"boot-preview")&&!a){startup_at=mono();startup_frame=-1;dirty=1;snprintf(reply,cap,"OK\n");return;}
 if(!strcmp(name,"home-state")&&!a){home_model(reply,cap);return;}
 if(!strcmp(name,"preview-asset")&&a&&b){preview_asset(a,b,reply,cap);return;}
 if(!strcmp(name,"capture")&&!a){if(startup_at)startup_draw(mono()-startup_at);else render();present();snprintf(reply,cap,ppm("/tmp/fracture-v3-screen.ppm")?"ERR capture\n":"OK\n");return;}
 if(!strcmp(name,"theme-get")&&!a){theme_json(reply,cap);return;}
 if(!strcmp(name,"theme-reset")&&!a){char path[640];Theme next=theme;theme_path(path,sizeof path,0);if(!theme_read(path,&next))return;theme_path(path,sizeof path,1);if(unlink(path)&&errno!=ENOENT)return;theme=next;dirty=1;snprintf(reply,cap,"OK\n");return;}
 if(!strcmp(name,"face-layout")&&a&&b){
  if(!face_ready||strcmp(a,cfg.face)){snprintf(reply,cap,"ERR active face changed\n");return;}
  if(!face_apply_studio(b)){snprintf(reply,cap,"ERR layout could not be saved\n");return;}
  dirty=1;snprintf(reply,cap,"OK\n");return;
 }
 if(!strcmp(name,"face-get")&&!a){if(face_ready)face_json(reply,cap);return;}
 if(!strcmp(name,"face-reset")&&!a){char path[640];face_path(path,sizeof path,1);if(unlink(path)&&errno!=ENOENT)return;if(!face_load())return;dirty=1;snprintf(reply,cap,"OK\n");return;}
 if(!a)return;
 if(!strcmp(name,"quiet-hours")&&!b){
  int mode,start,end,level,action=0,used=0;
  if(sscanf(a,"%d,%d,%d,%d%n",&mode,&start,&end,&level,&used)!=4||
     mode<0||mode>2||start<0||start>1439||end<0||end>1439||start==end||level<1||level>100)return;
  if(a[used]){
   if(a[used]!=','||!integer(a+used+1,1,2,&action)||(mode&&mode!=action))return;
  }
  if(mode||action)cfg.quiet_action=mode?mode:action;
  cfg.quiet_mode=mode;cfg.quiet_start=start;cfg.quiet_end=end;cfg.bedside_brightness=level;
 }
 else if(!strcmp(name,"clock-format")&&!b&&integer(a,0,24,&n)&&(n==0||n==12||n==24))cfg.clock_format=n;
 else if(!strcmp(name,"mute")&&!b&&integer(a,0,1,&n))cfg.muted=n;
 else if(!strcmp(name,"wallpaper-contrast")&&!b&&integer(a,0,1,&n))cfg.wallpaper_contrast=n;
 else if(!strcmp(name,"link")&&!b&&integer(a,0,1,&n)){int was=link_live();link_at=n?mono():0;if(was!=link_live())dirty=1;snprintf(reply,cap,"OK\n");return;}
 else if(!strcmp(name,"ui-timeout")&&a&&b&&integer(b,0,600,&n)){if(!strcmp(a,"notification")&&n>=1&&n<=120)cfg.notice_seconds=n;else if(!strcmp(a,"menu"))cfg.menu_timeout=n;else return;if(save()){cfg=old;return;}dirty=1;snprintf(reply,cap,"OK\n");return;}
 else if(!strcmp(name,"feature")&&a&&b&&integer(b,0,2,&n)){int *field=NULL;if(!strcmp(a,"telemetry")&&n<2)field=&cfg.telemetry;else if(!strcmp(a,"weather"))field=&cfg.weather;else if(!strcmp(a,"notifications")&&n<2)field=&cfg.notifications;else if(!strcmp(a,"media")&&n<2)field=&cfg.media;else if(!strcmp(a,"appearance"))field=&cfg.appearance;if(!field)return;*field=n;if(save()){cfg=old;return;}if(!cfg.telemetry)stats_at=0;if(!cfg.weather)weather_at=0;if(!cfg.notifications){notice_clear();notice_icons_clear();}if(!cfg.media){media_at=0;media_release_art();}dirty=1;snprintf(reply,cap,"OK\n");return;}
 else if(!strcmp(name,"hold-indicator")&&!b&&integer(a,0,1,&n)){cfg.hold_indicator=n;if(save()){cfg=old;return;}dirty=1;snprintf(reply,cap,"OK\n");return;}
 else if(!strcmp(name,"stopwatch")&&!b){if(!strcmp(a,"toggle"))watch_toggle();else if(!strcmp(a,"reset"))watch_start=watch_elapsed=watch_lap=0;else if(!strcmp(a,"lap"))watch_lap=watch_elapsed+(watch_start?mono()-watch_start:0);else return;dirty=1;snprintf(reply,cap,"OK\n");return;}

 else if(!strcmp(name,"theme-set")&&b){Theme next=theme;if(!theme_field(&next,a,b))return;if(!theme_save(&next)){snprintf(reply,cap,"ERR theme persistence\n");return;}theme=next;dirty=1;snprintf(reply,cap,"OK\n");return;}
 else if(!strcmp(name,"theme-save")&&!b){char path[640];FILE *exists;if(!theme_id(a))return;strcpy(cfg.theme_name,a);theme_path(path,sizeof path,1);exists=fopen(path,"r");if(exists){fclose(exists);cfg=old;snprintf(reply,cap,"ERR theme name already exists\n");return;}if(!theme_save(&theme)||save()){cfg=old;return;}dirty=1;snprintf(reply,cap,"OK\n");return;}
 else if(!strcmp(name,"face")&&!b){if(strlen(a)>=sizeof cfg.face||!identifier(a))return;strcpy(cfg.face,a);if(!face_load()){cfg=old;return;}if(save()){cfg=old;face_load();return;}dirty=1;snprintf(reply,cap,"OK\n");return;}
 else if(!strcmp(name,"face-set")&&b&&face_ready){Face next=face;unsigned char *data=NULL;if(!face_field(&next,a,b))return;
 if(strcmp(next.atlas,face.atlas)&&!face_atlas(&next,&data))return;
 if(!face_save(&next)){free(data);snprintf(reply,cap,"ERR face persistence\n");return;}if(data){free(face_pixels);face_pixels=data;atlas_hash=content_hash(data,170000);}face=next;dirty=1;snprintf(reply,cap,"OK\n");return;}

 else if(!strcmp(name,"profile")&&!b){for(i=0;i<3;i++)if(!strcmp(a,profiles[i])){set_profile(i);break;}if(i==3)return;}
 else if(!strcmp(name,"theme")&&!b){if(!theme_id(a))return;strcpy(cfg.theme_name,a);if(!theme_load()){cfg=old;return;}}
 else if(!strcmp(name,"brightness")&&!b&&integer(a,1,100,&n))cfg.brightness=n;
 else if(!strcmp(name,"dynamic-brightness")&&!b&&integer(a,0,1,&n))cfg.dynamic_brightness=n;
 else if(!strcmp(name,"offset")&&!b&&integer(a,-720,840,&n))cfg.offset=n;
 else if(!strcmp(name,"timer")&&!b&&integer(a,0,86400,&n)){timer_end=n?mono()+n:0;alert=0;}
 else if(!strcmp(name,"alarm")&&!b&&!strcmp(a,"off"))cfg.alarm_hour=-1;
 else if(!strcmp(name,"alarm")&&b&&integer(a,0,23,&n)&&integer(b,0,59,&m)){cfg.alarm_hour=n;cfg.alarm_minute=m;}
 else if(!strcmp(name,"stats-bundle")&&cfg.telemetry&&a&&b){int c,r,temp,down,up;char extra;if(sscanf(a,"%d,%d,%d,%d,%d%c",&c,&r,&temp,&down,&up,&extra)!=5||c<0||c>100||r<0||r>100||temp< -1000||temp>1500||down< -1||up< -1||(strcmp(b,"hub")&&strcmp(b,"pc")))return;cpu=c;ram=r;net_down=down;net_up=up;stats_at=mono();if(temp>=-500){cpu_temp=temp;temp_at=stats_at;temp_pc=!strcmp(b,"pc");}}
 else if(!strcmp(name,"stats-temp")&&cfg.telemetry&&(!b||!strcmp(b,"hub")||!strcmp(b,"pc"))&&integer(a,-1000,1500,&n)){cpu_temp=n;temp_at=mono();temp_pc=b&&!strcmp(b,"pc");}
 else if(!strcmp(name,"stats-extra")&&cfg.telemetry&&a&&b&&integer(a,-1,100,&n)){char extra;int down,up;if(sscanf(b,"%d,%d%c",&down,&up,&extra)!=2||down< -1||up< -1)return;disk_usage=n;net_down=down;net_up=up;}
 else if(!strcmp(name,"stats")&&cfg.telemetry&&b&&integer(a,0,100,&n)&&integer(b,0,100,&m)){cpu=n;ram=m;stats_at=mono();}
 else if(!strcmp(name,"event")&&!b){if(strcmp(a,"tap")&&strcmp(a,"double")&&strcmp(a,"hold")&&strcmp(a,"power")&&strcmp(a,"long")&&strcmp(a,"home")&&strcmp(a,"back"))return;event(a);}
 else if(!strcmp(name,"time")&&!b&&integer(a,1700000000,2147483647,&n)){struct timeval tv;tv.tv_sec=n;tv.tv_usec=0;if(settimeofday(&tv,NULL)){snprintf(reply,cap,"ERR time unavailable\n");return;}}
 else return;
 if(memcmp(&old,&cfg,sizeof cfg)&&save()){cfg=old;theme_load();snprintf(reply,cap,"ERR settings persistence\n");return;}if(notifications_muted())notice_clear();brightness();dirty=1;snprintf(reply,cap,"OK\n");}
static void stop(int sig){(void)sig;running=0;}
static int control(int argc,char **argv){int s,i;struct sockaddr_un addr;char line[CONTROL_LINE_SIZE],reply[20000];size_t used=0;ssize_t n;
 if(argc<1)return 2;line[0]=0;for(i=0;i<argc;i++){if(strlen(argv[i])+used+2>=sizeof line)return 2;used+=(size_t)snprintf(line+used,sizeof line-used,"%s%s",i?" ":"",argv[i]);}strcat(line,"\n");
 s=socket(AF_UNIX,SOCK_STREAM,0);if(s<0)return 1;memset(&addr,0,sizeof addr);addr.sun_family=AF_UNIX;strcpy(addr.sun_path,SOCK);if(connect(s,(struct sockaddr*)&addr,sizeof addr)){perror("connect");close(s);return 1;}
 if(write(s,line,strlen(line))!=(ssize_t)strlen(line)){close(s);return 1;}used=0;while(used+1<sizeof reply&&(n=read(s,reply+used,sizeof reply-used-1))>0)used+=n;reply[used]=0;close(s);fputs(reply,stdout);return used&&strncmp(reply,"ERR",3)?0:1;}
static int framebuffer(void){size_t end;fb=open("/dev/fb",O_RDWR);if(fb<0)return -1;if(ioctl(fb,FBIOGET_FSCREENINFO,&fix)||ioctl(fb,FBIOGET_VSCREENINFO,&var)){close(fb);fb=-1;return -1;}
 end=(var.yoffset+H-1)*fix.line_length+(var.xoffset+W)*2;if(var.xres!=W||var.yres!=H||var.bits_per_pixel!=16||var.red.offset!=11||var.green.offset!=5||var.blue.offset!=0||end>fix.smem_len){close(fb);fb=-1;return -1;}
 mapped_size=fix.smem_len;mapped=mmap(NULL,mapped_size,PROT_READ|PROT_WRITE,MAP_SHARED,fb,0);if(mapped==MAP_FAILED){mapped=NULL;close(fb);fb=-1;return -1;}return 0;}
static void inputs(double now){struct input_event e;ssize_t n;
 if(input>=0)while((n=read(input,&e,sizeof e))==(ssize_t)sizeof e){int down=-1;if(e.type==EV_KEY&&e.code==BTN_TOUCH)down=e.value!=0;if(e.type==EV_ABS&&e.code==ABS_PRESSURE)down=e.value>0;
 if(down==1&&!touch_down){touch_down=1;touch_at=now;touch_held=0;}else if(down==0&&touch_down){touch_down=0;if(!touch_held&&now-touch_at>=0.06){if(tap_due&&now<tap_due){tap_due=0;event("double");}else tap_due=now+0.32;}}}
 if(touch_down&&!touch_held&&now-touch_at>=0.7){touch_held=1;tap_due=0;event("hold");}
 if(tap_due&&now>=tap_due){tap_due=0;event("tap");}
 power_poll(now);
 if(power_due&&now>=power_due){power_due=0;event("power");}}
/* Startup breadcrumbs on the card, plus a watchdog. Console output is lost at
 * boot, so without these a unit stuck on the logo leaves no evidence. If no
 * screen is drawn in time SIGALRM ends the process and boot.sh retries. */
#define BOOT_WATCHDOG_SECONDS 25 /* under boot.sh's 30 s "healthy run" mark */
static int boot_watching;
static void boot_stage(const char *stage){
 char path[640],old[650];const char *slash=strrchr(config_path,'/');struct stat info;FILE *f;
 snprintf(path,sizeof path,"%.*s/boot.log",slash?(int)(slash-config_path):1,slash?config_path:".");
 if(!stat(path,&info)&&info.st_size>8192){snprintf(old,sizeof old,"%s.old",path);rename(path,old);}
 if(!(f=fopen(path,"a")))return;
 fprintf(f,"%ld pid=%ld %s %s\n",(long)time(NULL),(long)getpid(),FRACTURE_VERSION,stage);
 fflush(f);fsync(fileno(f));fclose(f);
}
static void boot_ready(void){if(!boot_watching)return;alarm(0);boot_watching=0;boot_stage("ready");}
static int daemon_run(int seconds){struct sockaddr_un addr;struct pollfd p[3];double start=mono(),last_tick=-1,backlight_due=0;int count,client,last_bedside=-1,last_mute=-1,last_horizon_frame=-1;char line[CONTROL_LINE_SIZE],reply[20000];FILE *pid;struct tm t;
 lockfd=open("/tmp/fracture-v3.lock",O_CREAT|O_RDWR,0600);if(lockfd<0||flock(lockfd,LOCK_EX|LOCK_NB)){fprintf(stderr,"Already running\n");return 1;}
 if(framebuffer()){perror("framebuffer");boot_stage("FAILED to open screen");return 1;}boot_stage("screen open");listener=socket(AF_UNIX,SOCK_STREAM,0);if(listener<0)return 1;memset(&addr,0,sizeof addr);addr.sun_family=AF_UNIX;strcpy(addr.sun_path,SOCK);unlink(SOCK);umask(077);
 if(bind(listener,(struct sockaddr*)&addr,sizeof addr)||listen(listener,4)){perror("control socket");boot_stage("FAILED to open control socket");return 1;}
 input=open("/dev/input/event0",O_RDONLY|O_NONBLOCK);
#ifdef __arm__
 gpio=open("/dev/hwstatus",O_RDONLY|O_NONBLOCK);if(gpio>=0){GPIO_BUTTON_EVENT b;if(!ioctl(gpio,IOR_BUTTON_EVENT,&b))last_button=b.sequence;}
 light=open("/dev/pwm",O_RDONLY|O_NONBLOCK);if(light>=0)old_light=ioctl(light,IOR_BACKLIGHT_CURRENT,0);
#endif
 power_open();brightness();boot_stage("hardware open");signal(SIGTERM,stop);signal(SIGINT,stop);signal(SIGPIPE,SIG_IGN);pid=fopen("/tmp/fracture-v3.pid","w");if(pid){fprintf(pid,"%ld\n",(long)getpid());fclose(pid);}
 fprintf(stderr,"FractureOS %s running\n",FRACTURE_VERSION);
 if(access("/tmp/fracture-started",F_OK)){int marker=open("/tmp/fracture-started",O_WRONLY|O_CREAT,0600);if(marker>=0)close(marker);startup_at=mono();}
 while(running){double now=mono();int wait_ms=50,scene_moving=0;if(seconds>0&&now-start>=seconds)break;inputs(now);menu_timeout_tick(now);if(link_at&&now-link_at>=15){link_at=0;dirty=1;}if(weather_at&&now-weather_at>=1800){weather_at=0;dirty=1;}if(stats_at&&now-stats_at>=7){stats_at=0;dirty=1;}if(notice_until&&now>=notice_until){notice_clear();dirty=1;}if(media_at&&now-media_at>=20){media_at=0;media_release_art();lyrics_reset("Windows media is offline");dirty=1;}if(menu_anim_start){dirty=1;if(now-menu_anim_start>=0.18)menu_anim_start=0;}
 if(timer_end&&now>=timer_end){timer_end=0;alert=1;dirty=1;}
 localtime_now(&t);
 {int scheduled=quiet_schedule_active(&t),bedside=cfg.profile==2||(scheduled&&cfg.quiet_mode==2),muted=cfg.muted||bedside||scheduled;
 reap_child(&chime_pid);
 developer_usb_reap();
 if(bedside!=last_bedside){brightness();dirty=1;last_bedside=bedside;}
 if(muted!=last_mute){if(muted)notice_clear();dirty=1;last_mute=muted;}}
 if(cfg.dynamic_brightness&&now>=backlight_due){
  brightness_apply(0);
  backlight_due=now+0.2;
 }
 if(t.tm_year>=120&&cfg.alarm_hour==t.tm_hour&&cfg.alarm_minute==t.tm_min&&cfg.last_alarm_day!=(t.tm_year*366+t.tm_yday)){cfg.last_alarm_day=t.tm_year*366+t.tm_yday;if(!save()){alert=2;dirty=1;}}
 if(alert){
  audio_stop();
  if(mirror_busy())mirror_release();
 }
 if(mirror_busy())mirror_step(now);
 if((!menu||horizon_menu_uses_scene())&&!alert&&!startup_at&&!mirror_busy()&&horizon_enabled()){
  time_t epoch;
  unsigned int phase=horizon_clock(&t,&epoch);
  HorizonTiming timing=horizon_timing(epoch,phase);
  int animate=!menu||horizon_loaded!=timing.scene||
   horizon_loaded_look!=horizon_look(horizon_weather_code())||horizon_weather_fade_until||
   (timing.scene!=timing.previous&&timing.step<=HORIZON_FPS*HORIZON_FADE_SECONDS);
  scene_moving=t.tm_year>=120&&animate;
  if(scene_moving&&(int)phase!=last_horizon_frame){last_horizon_frame=(int)phase;dirty=1;}
 }else last_horizon_frame=-1;
 {double tick=(timer_end||watch_start||(cfg.profile==1&&!last_bedside)||menu==PAGE_PLAYER||menu==PAGE_GPS||menu==PAGE_DEVELOPER||(face_ready&&!menu&&!alert&&(face.show_seconds||(face.colon&&face.blink&&!(face.hour_only&&t.tm_min==0)))))?(double)time(NULL):(double)(time(NULL)/60);if(tick!=last_tick){dirty=1;last_tick=tick;}}
 if(gps_wanted||gps_pid>0||gps_fix.at)gps_step(now);
 if(hub_pending||hub_state_at)hub_settings_tick(now);
 if(menu==PAGE_LYRICS&&lyrics_sync())dirty=1;
 if(startup_at){double elapsed=now-startup_at;if(elapsed>=1.4||menu||touch_down||power_down||mirror_frame){startup_at=0;dirty=1;}else if((int)(elapsed*12)!=startup_frame){startup_frame=(int)(elapsed*12);startup_draw(elapsed);present();dirty=0;}}
 if(dirty&&!startup_at){render();present();dirty=0;if(mapped)mirror_presented();boot_ready();}
 /* Sleep only to the next animation boundary, accounting for render time.
  * Keep the 50 ms idle input ceiling and wake immediately for socket I/O. */
 if(scene_moving){
  struct timeval tv;
  const int frame_us=1000000/HORIZON_FPS;
  int due;
  gettimeofday(&tv,NULL);
  due=(frame_us-tv.tv_usec%frame_us+999)/1000;
  if(due<wait_ms)wait_ms=due;
 }
 if(menu_anim_start){
  int due=33-(int)((mono()-now)*1000);
  if(due<wait_ms)wait_ms=due>0?due:1;
 }
 p[0].fd=listener;p[0].events=POLLIN;p[0].revents=0;p[1].fd=input;p[1].events=POLLIN;p[1].revents=0;p[2].fd=mirror_peer>=0?mirror_peer:mirror_listener;p[2].events=POLLIN;p[2].revents=0;count=poll(p,3,wait_ms);if(count>0&&(p[0].revents&POLLIN)){client=accept(listener,NULL,NULL);if(client>=0){struct timeval timeout={1,0};size_t used=0;ssize_t got;setsockopt(client,SOL_SOCKET,SO_RCVTIMEO,&timeout,sizeof timeout);setsockopt(client,SOL_SOCKET,SO_SNDTIMEO,&timeout,sizeof timeout);
 while(used+1<sizeof line){
  char *end;
  got=read(client,line+used,sizeof line-1-used);
  if(got<=0)break;
  end=memchr(line+used,'\n',got);
  if(end){used=(size_t)(end-line)+1;break;}
  used+=got;
 }line[used]=0;if(used&&line[used-1]=='\n'){command(line,reply,sizeof reply);if(write(client,reply,strlen(reply))<0)dirty=1;}close(client);}}}
#ifdef __arm__
 if(light>=0&&old_light>=0)ioctl(light,IOW_BACKLIGHT_UPDATE,old_light);
#endif
 audio_stop();gps_shutdown();mirror_release();if(power_regs)munmap((void*)power_regs,4096);lyrics_release();media_release_art();notice_release_art();notice_icons_clear();forecast_release();preview_cancel();wallpaper_gallery_release();horizon_release();wallpaper_release();if(mapped)munmap(mapped,mapped_size);if(fb>=0)close(fb);if(input>=0)close(input);if(gpio>=0)close(gpio);if(light>=0)close(light);close(listener);unlink(SOCK);unlink("/tmp/fracture-v3.pid");close(lockfd);return 0;}
int main(int argc,char **argv){int i,seconds=0;char asset_directory[640];const char *preview=NULL,*snapshot=NULL,*slash=strrchr(argv[0],'/');
 if(slash){snprintf(asset_directory,sizeof asset_directory,"%.*s/faces",(int)(slash-argv[0]),argv[0]);assets_path=asset_directory;}
 if(argc>1&&!strcmp(argv[1],"ctl")){alarm(5);return control(argc-2,argv+2);}
 for(i=1;i<argc;i++){if(!strcmp(argv[i],"--version")){puts(FRACTURE_VERSION);return 0;}else if(!strcmp(argv[i],"--config")&&i+1<argc)config_path=argv[++i];else if(!strcmp(argv[i],"--assets")&&i+1<argc)assets_path=argv[++i];else if(!strcmp(argv[i],"--seconds")&&i+1<argc)seconds=atoi(argv[++i]);else if(!strcmp(argv[i],"--preview")&&i+1<argc)preview=argv[++i];else if(!strcmp(argv[i],"--snapshot")&&i+1<argc)snapshot=argv[++i];else if(!strcmp(argv[i],"--at")&&i+1<argc)wall_override=(time_t)atol(argv[++i]);else{fprintf(stderr,"Unknown argument\n");return 2;}}
 if(!preview&&!snapshot){signal(SIGALRM,SIG_DFL);alarm(BOOT_WATCHDOG_SECONDS);boot_watching=1;boot_stage("start");}
 load();theme_load();face_load();ui_font_load();wallpaper_load();forecast_header();if(boot_watching)boot_stage("files loaded");if(preview){render();return ppm(preview)?1:0;}if(snapshot){int y;if(framebuffer())return 1;for(y=0;y<H;y++)memcpy(pixels+y*W,mapped+(y+var.yoffset)*fix.line_length+var.xoffset*2,W*2);return ppm(snapshot)?1:0;}return daemon_run(seconds);}

#endif /* FRACTURE_RENDER_ONLY */
