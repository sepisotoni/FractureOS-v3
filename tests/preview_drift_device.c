/* Renders the home screen with the real device code, then dumps exactly what the
 * device would export to the PC preview (model + assets) plus its own pixels.
 * usage: preview_drift_device ASSETS_DIR OUT_PREFIX [WALLPAPER_RGB565] [FACE] [studio] */
#define main fracture_program_main
#include "../device/src/fracture.c"
#undef main
#include <assert.h>
static void dump(const char *prefix,const char *suffix,const void *data,size_t size){char path[512];FILE *f;snprintf(path,sizeof path,"%s.%s",prefix,suffix);f=fopen(path,"wb");assert(f);if(size)assert(fwrite(data,1,size,f)==size);fclose(f);}
int main(int argc,char **argv){
 char root[]="/tmp/fracture-drift-XXXXXX",path[512],settings[512],reply[4096],model[8192];
 assert(argc>=3&&mkdtemp(root));
 snprintf(settings,sizeof settings,"%s/settings.cfg",root);config_path=settings;assets_path=argv[1];
 load();theme_load();
 snprintf(model,sizeof model,"face %s",argc>4?argv[4]:"aqua");command(model,reply,sizeof reply);assert(!strcmp(reply,"OK\n")&&face_ready);
 {char blink[]="face-set blink 0";command(blink,reply,sizeof reply);}
 ui_font_load();
 if(argc>3&&argv[3][0]){char buf[W*H*2];FILE *f=fopen(argv[3],"rb");FILE *o;assert(f&&fread(buf,1,sizeof buf,f)==sizeof buf);fclose(f);
  snprintf(path,sizeof path,"%s/wallpaper.rgb",root);
  o=fopen(path,"wb");assert(o&&fwrite(buf,1,sizeof buf,o)==sizeof buf);fclose(o);wallpaper_load();assert(wallpaper);unlink(path);}
 wall_override=1767268800; /* fixed instant: 2026-01-01 12:00:00 UTC */
 int settings_sample=argc>5&&!strcmp(argv[5],"settings");
 if(settings_sample){menu=PAGE_SETTINGS;selected=1;}
 else if(argc>5){
  snprintf(path,sizeof path,"%s/faces",root);
  assert(!mkdir(path,0700));
  snprintf(model,sizeof model,"face-layout %s 84,26,2,1|8,65,62,120|78,65,62,120|176,65,62,120|246,65,62,120|1,4,199,88,20|5,100,199,92,20|7,200,199,114,20",cfg.face);
  command(model,reply,sizeof reply);assert(!strcmp(reply,"OK\n"));
  face_path(path,sizeof path,1);unlink(path);
  snprintf(path,sizeof path,"%s/faces",root);assert(!rmdir(path));
  wall_override+=34*60;
 }
 if(!strcmp(cfg.face,"horizon")){
  /* Also exercise night-time weather and the now-playing footer over an
   * existing wallpaper. Scene changes must replace the exported asset. */
  cfg.offset=0;
  if(wallpaper){
   const time_t noon=wall_override;
   const int hours[]={5,8,17,20};
   const int scenes[]={HORIZON_NIGHT,HORIZON_DAWN,HORIZON_DAY,HORIZON_SUNSET,HORIZON_NIGHT};
   unsigned long hashes[4]={0};
   for(int i=0;i<4;i++){
    wall_override=noon+(hours[i]-12)*3600-1;
    render();
    assert(horizon_loaded==scenes[i] && horizon_image && horizon_hash);
    hashes[i]=horizon_hash;
    for(int j=0;j<i;j++)assert(hashes[j]!=hashes[i]);
    wall_override++;
    render();
    assert(horizon_loaded==scenes[i+1] && horizon_image && horizon_hash!=hashes[i]);
   }
   assert(horizon_hash==hashes[0]);
   assert(horizon_departing&&horizon_departing_scene==HORIZON_SUNSET);
   wall_override+=HORIZON_FADE_SECONDS;
   render();
   assert(!horizon_departing);
   cfg.weather=2;weather_code=63;weather_temp=246;weather_at=mono();
   cfg.media=1;media_at=media_clock_at=mono();media_duration=200;media_position_ms=75000;
   strcpy(media_title,"Midnight City");strcpy(media_artist,"M83");
   {
    uint16_t first[W*H];
    render();
    memcpy(first,pixels,sizeof first);
    wall_override_usec=250000;
    render();
    /* The rain moves, while the time, date and Now Playing stay legible. */
    assert(memcmp(first,pixels,sizeof first));
    wall_override_usec=0;
   }
  }
 }
 render();
 home_model(model,sizeof model);
 if(settings_sample){
  char *end=strstr(model,"\nEND\n");
  assert(end&&end-model+32<sizeof model);
  strcpy(end,"\npreview_settings=1\nEND\n");
 }
 dump(argv[2],"model",model,strlen(model));
 dump(argv[2],"dev565",pixels,sizeof pixels);
 dump(argv[2],"atlas",face_pixels,170000);
 dump(argv[2],"font",ui_font,ui_font?45699:0);
 unsigned long image_hash;
 uint16_t *image=home_wallpaper(&image_hash);
 if(!strcmp(cfg.face,"horizon")){
  assert(image && image!=wallpaper && image_hash);
  assert(horizon_loaded==(wallpaper?HORIZON_NIGHT:HORIZON_DAY));
 }
 dump(argv[2],"wallpaper",image,image?sizeof pixels:0);
 unlink(config_path);rmdir(root);return 0;}
