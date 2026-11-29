/* The hub supplies a snapshot of its custom history when the picker opens. */
#define WALLPAPER_CUSTOM_LIMIT 5
#define WALLPAPER_THUMB_W 80
#define WALLPAPER_THUMB_H 60
#define WALLPAPER_GALLERY_PATH "/tmp/fracture-wallpaper-gallery.rgb"
typedef struct {char id[49],name[19];} WallpaperOption;
static WallpaperOption wallpaper_options[WALLPAPER_CUSTOM_LIMIT];
static int wallpaper_option_count,wallpaper_options_ready;
static const char *wallpaper_presets[]={"Purple Blue","Midnight Sweep","Dual Current"};
static char wallpaper_request[49],wallpaper_result[81];
static unsigned int wallpaper_sequence;
static unsigned int wallpaper_gallery_generation,wallpaper_gallery_mask;
static uint16_t *wallpaper_gallery;

static void wallpaper_gallery_release(void){
 free(wallpaper_gallery);wallpaper_gallery=NULL;wallpaper_gallery_mask=0;
}

static int wallpaper_id_valid(const char *id){
 size_t n=strlen(id);
 return n>=4&&n<=48&&strspn(id,"abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_-")==n;
}

static int wallpaper_parse_options(char *list,WallpaperOption *options){
 int count=0;
 if(strcmp(list,"-")){
  while(list){
   char *id=strsep(&list,","),*name=strsep(&list,",");
   if(count>=WALLPAPER_CUSTOM_LIMIT||!wallpaper_id_valid(id)||!name||
      !decode_text(name,options[count].name,sizeof options[count].name))return -1;
   strcpy(options[count].id,id);
   count++;
  }
 }
 return count;
}

static int wallpaper_read_options(char *list,FILE *gallery_file){
 WallpaperOption options[WALLPAPER_CUSTOM_LIMIT];
 int count=wallpaper_parse_options(list,options);
 if(count<0)return 0;
 if(gallery_file){
  size_t pixels_per_gallery=(size_t)(4+count)*WALLPAPER_THUMB_W*WALLPAPER_THUMB_H;
  unsigned char mask[2];
  uint16_t *gallery;
  gallery=malloc(pixels_per_gallery*sizeof *gallery);
  if(!gallery||fread(mask,1,2,gallery_file)!=2||
     fread(gallery,sizeof *gallery,pixels_per_gallery,gallery_file)!=pixels_per_gallery||
     fgetc(gallery_file)!=EOF||ferror(gallery_file)){free(gallery);return 0;}
  wallpaper_gallery_release();
  wallpaper_gallery=gallery;
  wallpaper_gallery_mask=mask[0]|(unsigned int)mask[1]<<8;
 }
 memcpy(wallpaper_options,options,(size_t)count*sizeof options[0]);
 wallpaper_option_count=count;
 wallpaper_options_ready=1;
 return 1;
}

static void wallpaper_choose(int index){
 if(index==0)strcpy(wallpaper_request,"pc");
 else if(index<=3)snprintf(wallpaper_request,sizeof wallpaper_request,"%d",index);
 else strcpy(wallpaper_request,wallpaper_options[index-4].id);
 if(!++wallpaper_sequence)wallpaper_sequence=1;
 wallpaper_result[0]=0;
}
