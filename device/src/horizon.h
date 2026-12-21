/* The clear and wet sheets share the same scene order. Only the active
 * landscape and its transition source are cached. */
enum HorizonScene { HORIZON_SUNSET, HORIZON_NIGHT, HORIZON_DAWN, HORIZON_DAY };
enum HorizonLook { HORIZON_CLEAR, HORIZON_CLOUDY, HORIZON_WET };
enum { HORIZON_FPS=8, HORIZON_FADE_SECONDS=4 };
typedef struct {long day,rise,set;} HorizonSolarDay;
typedef struct {int scene,previous;unsigned int step;} HorizonTiming;
static HorizonSolarDay horizon_solar[7];
static int horizon_solar_count;

static int horizon_enabled(void){
    return face_ready && !strcmp(cfg.face,"horizon") && !face.studio_layout &&
           !face.layout && effective_profile()!=2;
}

static int horizon_solar_valid(HorizonSolarDay day){
    return day.day>=1700000000&&day.day<=2147483647L&&day.rise>=day.day&&
           day.set>day.rise&&day.set<=2147483647L&&day.set-day.day<86400;
}

static const HorizonSolarDay *horizon_solar_at(time_t epoch){
    for(int i=0;i<horizon_solar_count;i++)
        if(epoch>=horizon_solar[i].day&&epoch-horizon_solar[i].day<86400)
            return &horizon_solar[i];
    return NULL;
}

typedef struct {int seconds,rise,morning,set,night;} HorizonDay;

static HorizonDay horizon_day(time_t epoch,unsigned int phase){
    const HorizonSolarDay *solar=horizon_solar_at(epoch);
    HorizonDay day={(int)(phase/HORIZON_FPS),5*3600,8*3600,17*3600,20*3600};
    if(solar){
        int twilight;
        day.seconds=epoch-solar->day;
        day.rise=solar->rise-solar->day;
        day.set=solar->set-solar->day;
        twilight=(day.set-day.rise)/2;
        if(twilight>45*60) twilight=45*60;
        day.morning=day.rise+twilight;
        day.night=day.set+45*60;
    }
    return day;
}

static HorizonTiming horizon_timing(time_t epoch,unsigned int phase){
    const int scenes[]={HORIZON_NIGHT,HORIZON_DAWN,HORIZON_DAY,HORIZON_SUNSET,HORIZON_NIGHT};
    HorizonDay day=horizon_day(epoch,phase);
    int boundaries[]={day.rise,day.morning,day.set,day.night};
    int seconds=day.seconds;
    HorizonTiming timing={HORIZON_NIGHT,HORIZON_NIGHT,0};
    for(int i=3;i>=0;i--){
        if(seconds>=boundaries[i]){
            timing.scene=scenes[i+1];
            timing.previous=scenes[i];
            timing.step=(seconds-boundaries[i])*HORIZON_FPS+phase%HORIZON_FPS;
            break;
        }
    }
    return timing;
}

static int horizon_snow(int code){return (code>=71&&code<=77)||code==85||code==86;}
static int horizon_storm(int code){return code==95||code==96||code==99;}
static int horizon_wet(int code){
    return (code>=51&&code<=67)||(code>=80&&code<=82)||horizon_storm(code);
}
static int horizon_weather_code(void){return weather_visible()?weather_code:0;}
static enum HorizonLook horizon_look(int code){
    if(horizon_wet(code)) return HORIZON_WET;
    if(code==3||code==45||code==48||horizon_snow(code)) return HORIZON_CLOUDY;
    return HORIZON_CLEAR;
}

/* Position in the current local day at the animation's presentation rate. */
static unsigned int horizon_clock(struct tm *clock,time_t *utc){
    unsigned int usec=wall_override_usec;
    time_t epoch=wall_override;
#ifndef FRACTURE_RENDER_ONLY
    if(!epoch){
        struct timeval now;
        gettimeofday(&now,NULL);
        epoch=now.tv_sec;
        usec=now.tv_usec;
    }
#endif
    if(utc) *utc=epoch;
    localtime_at(clock,epoch);
    return (clock->tm_hour*3600+clock->tm_min*60+clock->tm_sec)*HORIZON_FPS+
           usec/(1000000/HORIZON_FPS);
}

static unsigned int horizon_blend_weight(unsigned int step){
    const unsigned int duration=HORIZON_FPS*HORIZON_FADE_SECONDS;
    if(step>=duration) return 32;
    /* Smoothstep on a 0..32 scale. */
    return (32*step*step*(3*duration-2*step)+duration*duration*duration/2)/
           (duration*duration*duration);
}

#ifndef FRACTURE_RENDER_ONLY
static int horizon_backlight(int maximum,HorizonTiming timing){
    static const int percentage[]={55,18,65,100}; /* sunset, night, dawn, day */
    unsigned int strength=horizon_blend_weight(timing.step);
    int scaled=percentage[timing.previous]*(32-strength)+percentage[timing.scene]*strength;
    int level=(maximum*scaled+1600)/3200;
    return level>0?level:1;
}
#endif

/* Blend the RGB565 channels together in two packed lanes. */
static uint16_t horizon_mix(uint16_t from,uint16_t to,unsigned int strength){
    const unsigned int mask=0x07e0f81f;
    unsigned int a=(from|((unsigned int)from<<16))&mask;
    unsigned int b=(to|((unsigned int)to<<16))&mask;
    unsigned int mix=((a*(32-strength)+b*strength)>>5)&mask;
    return (uint16_t)(mix|(mix>>16));
}

static uint16_t horizon_accent(HorizonTiming timing,int on_light){
    static const unsigned long vivid[]={0xff8854,0x83d9ff,0xffae85,0xffda78};
    static const unsigned long dark[]={0x90320d,0x075176,0x863e2d,0x6f4a03};
    const unsigned long *colors=on_light?dark:vivid;
    uint16_t accent=face_color(colors[timing.scene]);
    if(timing.previous==timing.scene) return accent;
    return horizon_mix(face_color(colors[timing.previous]),accent,horizon_blend_weight(timing.step));
}

static void horizon_menu_palette(HorizonTiming timing,uint16_t *ink,uint16_t *fill){
    uint16_t vivid=horizon_accent(timing,0);
    *ink=appearance_day?horizon_accent(timing,1):vivid;
    *fill=horizon_mix(theme_color(theme.surface),vivid,appearance_day?12:10);
}

static void horizon_menu_grade(uint16_t background){
    int x,y;
    for(y=0;y<H;y++){
        /* Leave the valley and road visible below the menu rows. */
        unsigned int shade=appearance_day?27:24;
        if(y>=145&&y<205)shade-=(y-145)*(appearance_day?4:11)/60;
        if(y>=205&&y<223)shade-=(223-y)*(appearance_day?4:11)/18;
        for(x=0;x<W;x++){
            int at=y*W+x;
            pixels[at]=horizon_mix(pixels[at],background,shade);
        }
    }
}

#ifndef FRACTURE_RENDER_ONLY
static uint16_t *horizon_image;
static uint16_t *horizon_menu_cache;
static int horizon_cached_day;
static uint16_t horizon_cached_bg;

static void horizon_drop_menu(void){
    free(horizon_menu_cache);
    horizon_menu_cache=NULL;
}
static uint16_t *horizon_departing;
static unsigned long horizon_hash;
static int horizon_loaded=-1;
static int horizon_departing_scene=-1;
static enum HorizonLook horizon_loaded_look;
static double horizon_weather_fade_until;

static void horizon_release_departing(void){
    free(horizon_departing);
    horizon_departing=NULL;
    horizon_departing_scene=-1;
    horizon_weather_fade_until=0;
}

static void horizon_release(void){
    horizon_drop_menu();
    free(horizon_image);
    horizon_image=NULL;
    horizon_hash=0;
    horizon_loaded=-1;
    horizon_release_departing();
}

static FILE *horizon_open(int scene,int wet){
    char path[680];
    FILE *file;
    snprintf(path,sizeof path,"%s/../ui/%s",assets_path,wet?"horizon-wet.bin":"horizon.bin");
    file=fopen(path,"rb");
    if(file&&fseek(file,scene*(long)sizeof pixels,SEEK_SET)){
        fclose(file);
        return NULL;
    }
    return file;
}

static uint16_t *horizon_read_frame(int scene,int wet){
    FILE *file=horizon_open(scene,wet);
    uint16_t *image=NULL;
    if(!file) return NULL;
    image=malloc(sizeof pixels);
    if(image&&fread(image,sizeof pixels,1,file)!=1){
        free(image);
        image=NULL;
    }
    fclose(file);
    return image;
}

static uint16_t *horizon_read(int scene,enum HorizonLook look){
    enum { SKY_END=172, ROAD_START=188 };
    uint16_t *image;
    FILE *wet;
    int y,x;
    uint16_t row[W];
    if(look==HORIZON_CLEAR) return horizon_read_frame(scene,0);
    if(look==HORIZON_WET){
        image=horizon_read_frame(scene,1);
        return image?image:horizon_read_frame(scene,0);
    }
    image=horizon_read_frame(scene,0);
    if(!image) return NULL;
    /* Cloud and fog use the storm sky, with the dry foreground below it.
     * Blend the valley between them to avoid a hard join across the hills. */
    wet=horizon_open(scene,1);
    if(wet){
        for(y=0;y<ROAD_START&&fread(row,sizeof row,1,wet)==1;y++){
            if(y<SKY_END) memcpy(image+y*W,row,sizeof row);
            else{
                unsigned int strength=(ROAD_START-y)*32/(ROAD_START-SKY_END);
                for(x=0;x<W;x++)
                    image[y*W+x]=horizon_mix(image[y*W+x],row[x],strength);
            }
        }
        fclose(wet);
    }
    return image;
}

static unsigned int horizon_weather_fade_weight(void){
    double remaining=horizon_weather_fade_until-mono();
    if(remaining<=0) return 32;
    if(remaining>=HORIZON_FADE_SECONDS) return 0;
    return horizon_blend_weight((unsigned int)((HORIZON_FADE_SECONDS-remaining)*HORIZON_FPS));
}

static void horizon_load(int scene,enum HorizonLook look){
    int same_scene;
    if(scene==horizon_loaded&&look==horizon_loaded_look) return;
    horizon_drop_menu();
    same_scene=scene==horizon_loaded&&horizon_image;
    if(same_scene){
        /* A new report can arrive mid-fade. Start from the visible blend. */
        if(horizon_departing&&horizon_weather_fade_until){
            unsigned int strength=horizon_weather_fade_weight();
            for(int i=0;i<W*H;i++)
                horizon_image[i]=horizon_mix(horizon_departing[i],horizon_image[i],strength);
        }
        horizon_release_departing();
        horizon_departing=horizon_image;
        horizon_departing_scene=scene;
    }else horizon_release();
    horizon_loaded=scene;
    horizon_loaded_look=look;
    horizon_image=horizon_read(scene,look);
    if(horizon_image&&same_scene) horizon_weather_fade_until=mono()+HORIZON_FADE_SECONDS;
    if(!horizon_image) horizon_release_departing();
    horizon_hash=horizon_image?content_hash((const unsigned char *)horizon_image,sizeof pixels):0;
}

static int horizon_crossfade(HorizonTiming timing){
    int previous=timing.previous;
    unsigned int step=timing.step;
    unsigned int strength;
    int i;
    if(horizon_weather_fade_until){
        strength=horizon_weather_fade_weight();
        if(strength<32){
            for(i=0;i<W*H;i++) pixels[i]=horizon_mix(horizon_departing[i],horizon_image[i],strength);
            return 1;
        }
        horizon_release_departing();
    }
    if(!horizon_image||previous==horizon_loaded||step>=HORIZON_FPS*HORIZON_FADE_SECONDS){
        if(horizon_departing_scene>=0) horizon_release_departing();
        return 0;
    }
    if(horizon_departing_scene!=previous){
        horizon_release_departing();
        horizon_departing_scene=previous;
        horizon_departing=horizon_read(previous,horizon_loaded_look);
    }
    if(!horizon_departing) return 0;
    strength=horizon_blend_weight(step);
    for(i=0;i<W*H;i++) pixels[i]=horizon_mix(horizon_departing[i],horizon_image[i],strength);
    return 1;
}

static int horizon_menu_frame(uint16_t background,time_t epoch,unsigned int phase){
    HorizonTiming timing=horizon_timing(epoch,phase);
    horizon_load(timing.scene,horizon_look(horizon_weather_code()));
    if(!horizon_image) return 0;
    /* During fades every frame is different. Afterward reuse the graded
     * landscape for selection animations, never the text or controls. */
    if(horizon_crossfade(timing)){
        horizon_drop_menu();
        horizon_menu_grade(background);
    }else if(horizon_menu_cache&&horizon_cached_day==appearance_day&&horizon_cached_bg==background){
        memcpy(pixels,horizon_menu_cache,sizeof pixels);
    }else{
        memcpy(pixels,horizon_image,sizeof pixels);
        horizon_menu_grade(background);
        if(!horizon_menu_cache) horizon_menu_cache=malloc(sizeof pixels);
        if(horizon_menu_cache){
            memcpy(horizon_menu_cache,pixels,sizeof pixels);
            horizon_cached_day=appearance_day;
            horizon_cached_bg=background;
        }
    }
    horizon_menu_palette(timing,&horizon_menu_ink,&horizon_menu_fill);
    return 1;
}

static uint16_t *home_wallpaper(unsigned long *hash){
    if(horizon_enabled()){
        struct tm clock;
        time_t epoch;
        unsigned int phase=horizon_clock(&clock,&epoch);
        horizon_load(horizon_timing(epoch,phase).scene,horizon_look(horizon_weather_code()));
        *hash=horizon_hash;
        return horizon_image;
    }
    *hash=wallpaper_hash;
    return wallpaper;
}
#endif

static unsigned int horizon_wave(unsigned int frame,unsigned int half_period){
    unsigned int step=frame%(2*half_period);
    return step<=half_period?step:2*half_period-step;
}

static void horizon_light(int x,int y,uint16_t color,unsigned int strength){
    if((unsigned int)x<W&&(unsigned int)y<H)
        pixels[y*W+x]=horizon_mix(pixels[y*W+x],color,strength);
}

typedef struct {int x,y,moon,opacity;} HorizonBody;

static HorizonBody horizon_body(HorizonDay day){
    HorizonBody body={0,0,0,0};
    int now=day.seconds,begin=day.rise,end=day.set;
    int position,distance,elapsed;
    if(now<begin||now>=end){
        /* Follow a decorative nocturnal arc. Solar events cannot predict
         * actual lunar altitude, phase or moonrise. Wrap across midnight. */
        body.moon=1;
        begin=day.night;
        end=86400+day.rise;
        if(now<day.rise) now+=86400;
    }
    if(now<=begin||now>=end||end<=begin) return body;
    elapsed=now-begin;
    position=elapsed*512/(end-begin);
    distance=end-now<elapsed?end-now:elapsed;
    body.opacity=distance>=240?32:(distance*32)/240;
    body.x=66+position*196/512;
    /* Reserve the clear band between the clock digits and the ridge. */
    body.y=169-(body.moon?38:42)*4*position*(512-position)/(512*512);
    return body;
}

/* The original landscapes have fixed discs near the same bend. Feather
 * across the nearby sky colors before drawing the new body. Use the same
 * scanline reconstruction on the TomTom and in the live preview. */
static void horizon_cover_artwork_body(int scene){
    /* Sunset, night, dawn and day respectively. The glow on the clouds
     * stays in the art. Only reconstruct the baked disc and its fringe. */
    static const unsigned char bounds[][4]={{210,164,16,12},{215,154,13,13},
                                             {212,169,13,11},{215,156,16,15}};
    int cx=bounds[scene][0],cy=bounds[scene][1];
    int rx=bounds[scene][2],ry=bounds[scene][3];
    unsigned int horizontal[33],sample[33];
    for(int dx=-rx;dx<=rx;dx++){
        horizontal[dx+rx]=dx*dx*256/(rx*rx);
        sample[dx+rx]=(dx+rx+1)*32/(2*rx+2);
    }
    for(int dy=-ry;dy<=ry;dy++){
        int y=cy+dy,offset=y*W+cx;
        uint16_t left=pixels[offset-rx-1],right=pixels[offset+rx+1];
        unsigned int vertical=dy*dy*256/(ry*ry);
        for(int dx=-rx;dx<=rx;dx++){
            unsigned int distance=horizontal[dx+rx]+vertical;
            if(distance>=256) continue;
            unsigned int strength=distance<=145?32:(256-distance)*32/111;
            uint16_t sky=horizon_mix(left,right,sample[dx+rx]);
            horizon_light(cx+dx,y,sky,strength);
        }
    }
}

static void horizon_celestial(HorizonDay day,HorizonTiming timing,int cloudy){
    HorizonBody body=horizon_body(day);
    uint16_t colour=body.moon?rgb(215,231,255):rgb(255,226,145);
    int radius=body.moon?7:9,halo=radius+7;
    if(cloudy) return;
    horizon_cover_artwork_body(timing.scene);
#ifndef FRACTURE_RENDER_ONLY
    if(timing.previous!=timing.scene&&timing.step<HORIZON_FADE_SECONDS*HORIZON_FPS)
        horizon_cover_artwork_body(timing.previous);
#endif
    if(!body.opacity) return;
    for(int y=-halo;y<=halo;y++){
        /* The ridge occludes either body before it clears the valley. */
        if(body.y+y>165) continue;
        for(int x=-halo;x<=halo;x++){
            int distance=x*x+y*y;
            int shade=0;
            if(distance<=radius*radius){
                if(body.moon&&(x+3)*(x+3)+(y+2)*(y+2)<radius*radius)
                    continue;
                shade=31;
            }else if(!body.moon&&distance<halo*halo){
                shade=(halo*halo-distance)*12/(halo*halo-radius*radius);
            }
            if(shade) horizon_light(body.x+x,body.y+y,colour,shade*body.opacity/32);
        }
    }
}

/* Soft horizontal wisps. Taper horizontally and vertically into the art. */
static void horizon_mist(int x,int y,int width,int depth,uint16_t color,int opacity){
    int dx,dy;
    for(dy=-depth+1;dy<depth;dy++){
        int half=width*(depth-abs(dy))/depth;
        int strength=opacity*(depth-abs(dy))/depth;
        int left=x-half<0?-x:-half;
        int right=x+half>=W?W-1-x:half;
        int at=(y+dy)*W+x;
        int slope;
        if(!half||!strength) continue;
        slope=(strength<<8)/half;
        for(dx=left;dx<=right;dx++){
            int alpha=(slope*(half-abs(dx)))>>8;
            pixels[at+dx]=horizon_mix(pixels[at+dx],color,alpha);
        }
    }
}

static void horizon_traffic(unsigned int phase,int wet){
    const unsigned int travel=HORIZON_FPS*6;
    unsigned int elapsed=phase%(HORIZON_FPS*8);
    const uint16_t lamp=rgb(255,127,97);
    int distance,x,y,gap;
    if(elapsed>=travel) return;
    /* The artworks share this bend. Follow the right lane towards the valley. */
    distance=38-(int)(elapsed*38/travel);
    x=115+distance*distance/27;
    y=185+distance;
    gap=distance>24?3:distance>10?2:1;
    for(int i=-gap-1;i<=gap+1;i++){
        horizon_light(x+i,y-1,rgb(21,22,36),20);
        horizon_light(x+i,y+1,lamp,5);
    }
    for(int side=-1;side<=1;side+=2){
        int light_x=x+side*gap;
        horizon_light(light_x,y,lamp,30);
        if(distance>16) horizon_light(light_x+side,y,lamp,15);
        if(wet){
            horizon_light(light_x,y+2,lamp,15);
            horizon_light(light_x,y+3,lamp,9);
            if(distance>16) horizon_light(light_x,y+4,lamp,6);
        }
    }
}

static void horizon_rain(unsigned int frame,int heavy,int snow){
    int i;
    uint32_t seed=576137u;
    uint16_t shade=snow?rgb(229,239,255):rgb(170,198,241);
    for(i=0;i<(heavy?82:snow?40:56);i++){
        unsigned int age;
        int x,y,j,speed;
        seed=1664525u*seed+1013904223u;
        speed=snow?1+(seed>>30)%2:8+(seed>>30);
        age=((seed>>16)%240+frame*speed)%(snow?204:220);
        y=18+(int)age;
        x=(int)((seed&1023)+frame/2)%(W+24)-12;
        if(snow){
            x+=(int)horizon_wave(frame+(seed>>23),17)-8;
            horizon_light(x,y,shade,10+(i%3)*4);
            if(i%5==0) horizon_light(x-1,y,shade,7);
            continue;
        }
        x-=(int)age/5-22;
        for(j=0;j<(heavy?9:7);j++) horizon_light(x-j/2,y+j,shade,9+j);
    }
}

static void horizon_atmosphere(int scene,unsigned int phase){
    static const uint16_t stars[][2]={{137,21},{171,12},{210,26},{204,54},
                                          {222,112},{171,93},{283,40},{65,122}};
    static const unsigned char lake[][2]={{183,179},{207,182},{255,178},{232,185},{194,190}};
    unsigned int i;
    int code=horizon_weather_code();
    int storm=horizon_storm(code);
    int snow=horizon_snow(code);
    int rain=horizon_wet(code);
    int fog=code==45||code==48;
    if(scene==HORIZON_NIGHT&&horizon_look(code)==HORIZON_CLEAR){
        for(i=0;i<sizeof stars/sizeof stars[0];i++){
            unsigned int glow=horizon_wave(phase+i*11,17+i%4*3);
            horizon_light(stars[i][0],stars[i][1],rgb(210,227,255),4+glow/2);
            if(i%3==1&&glow>12) horizon_light(stars[i][0]+1,stars[i][1],rgb(135,175,244),glow/4);
        }
    }
    if(!fog&&!rain&&!snow){
        uint16_t color=scene==HORIZON_NIGHT?rgb(255,193,105):rgb(255,225,137);
        for(i=0;i<sizeof lake/sizeof lake[0];i++){
            int x=lake[i][0]+(int)horizon_wave(phase/2+i*9,12)-6;
            horizon_light(x,lake[i][1],color,4+horizon_wave(phase+i*7,13)/2);
            horizon_light(x+1,lake[i][1],color,6);
        }
    }
    horizon_traffic(phase,rain);
    if(fog||code==3||storm){
        uint16_t tint=scene==HORIZON_NIGHT?rgb(141,157,200):rgb(207,214,234);
        int drift=(int)horizon_wave(phase/2,92)-46;
        if(fog){
            horizon_mist(103+drift,159,136,10,tint,15);
            horizon_mist(230-drift,173,130,8,tint,14);
            horizon_mist(137+drift/2,193,117,7,tint,10);
        }else{
            horizon_mist(225-drift,128,115,7,tint,storm?14:8);
        }
    }
    if(rain||snow) horizon_rain(phase,storm||code==65||code==82,snow);
    if(storm&&phase%(HORIZON_FPS*16)<2){
        /* A distant fork in the sky. No change to the backlight or digits. */
        const uint16_t bolt=rgb(192,201,255);
        int x=258,j;
        for(j=113;j<=141;j++){
            x+=j<124?-1:j<130?1:-1;
            horizon_light(x,j,bolt,22);
            horizon_light(x+1,j,bolt,8);
            if(j>=121&&j<=133) horizon_light(250+(j-121)/2,j,bolt,15);
        }
    }
}

static void horizon_weather(int night,uint16_t fg){
    char temperature[12];
    int x;
    uint16_t sky,sun=rgb(255,199,93);
    if(!weather_visible()) return;
    snprintf(temperature,sizeof temperature,"%s%d",weather_temp<0?"-":"",(abs(weather_temp)+5)/10);
    x=W-14-21-(ui_font?ui_width(temperature,2):12*(int)strlen(temperature));
    text(x,8,temperature,2,fg);
    rounded(W-34,11,6,6,3,fg);
    rounded(W-32,13,2,2,1,pixels[10*W+W-33]);
    text(W-27,8,"C",2,fg);
    x-=30;
    sky=pixels[15*W+x];
    if(weather_code<=2){
        if(night){
            rounded(x+2,7,15,15,7,fg);
            rounded(x+7,5,13,13,6,sky);
        }else rounded(x+1,7,15,15,7,sun);
        if(weather_code>0){
            rounded(x+4,17,21,8,4,rgb(193,202,247));
            rounded(x+10,13,10,10,5,fg);
            rounded(x+5,18,19,5,2,fg);
        }
    }else weather_icon(x,5,weather_code,fg,sky);
}

static void horizon_music(uint16_t fg,uint16_t accent,int second){
    int i,x,y,filled,width,available=W-56;
    static const int heights[]={5,9,14,11,7,12};
    const uint16_t shade=rgb(4,6,20);
    /* Fade the foreground only behind active metadata. Use the packed
     * blend so this shading stays cheap when the landscape animates. */
    for(y=195;y<H;y++){
        unsigned int strength=y<212?17*(y-194)/18:17;
        for(x=0;x<W;x++) pixels[y*W+x]=horizon_mix(pixels[y*W+x],shade,strength);
    }
    for(i=0;i<4;i++){
        int h=media_playing?heights[(second+i)%6]:4;
        rect(15+i*5,223-h,3,h,accent);
    }
    width=measured(media_title);
    text_fit(42,207,media_title,available,1,fg);
    if(media_artist[0] && available-width>54){
        rounded(49+width,214,4,4,2,rgb(190,187,226));
        text_fit(60+width,207,media_artist,available-width-18,1,rgb(209,205,238));
    }
    if(media_duration<=0) return;
    filled=(int)(playback_ms()*(W-30)/(1000.0*media_duration));
    rect(15,228,W-30,3,rgb(71,71,110));
    rect(15,228,filled,3,accent);
}

static void horizon_notice_icon(int x,int y,uint16_t accent,uint16_t surface){
    int col,row;
    if(!notice_art){
        rounded(x,y,18,18,5,horizon_mix(surface,accent,8));
        rounded(x+5,y+4,8,8,3,accent);
        rounded(x+4,y+10,10,2,1,accent);
        rect(x+8,y+13,2,2,accent);
        return;
    }
    for(row=0;row<18&&y+row<H;row++){
        int dy=row<4?4-row:row>13?row-13:0;
        for(col=0;col<18;col++){
            int dx=col<4?4-col:col>13?col-13:0;
            if(dx*dx+dy*dy<=16) pixels[(y+row)*W+x+col]=notice_art[(row*48/18)*48+col*48/18];
        }
    }
}

static void horizon_notice(int scene,uint16_t fg,uint16_t accent){
    static const unsigned long surfaces[]={0x26152c,0x101a2e,0x2d1a39,0x10243e};
    const uint16_t surface=face_color(surfaces[scene]);
    const uint16_t border=horizon_mix(surface,accent,13);
    const uint16_t body_color=rgb(221,228,242);
    const int left=12,width=W-24,height=84,radius=13;
    double remaining=notice_until-mono(),visible=1.0;
    int lifetime=notice_span,top,row,x,bar=0;
    if(lifetime>0){
        /* Show new messages in place and ease the card down on expiry. */
        if(remaining<0.5) visible=remaining*2;
        if(visible<0) visible=0;
        bar=(int)((width-26)*remaining/lifetime);
        if(bar>width-26) bar=width-26;
    }
    top=H-height-8+(int)((height+8)*(1-visible)*(1-visible)+0.5);
    if(top>=H) return;
    for(row=0;row<height&&top+row<H;row++){
        int dy=row<radius?radius-1-row:row>=height-radius?row-(height-radius):0;
        int inset=0;
        int at=(top+row)*W;
        while((radius-inset)*(radius-inset)+dy*dy>radius*radius) inset++;
        for(x=left+inset;x<left+width-inset;x++){
            if(row==0||row==height-1||x==left+inset||x==left+width-inset-1)
                pixels[at+x]=border;
            else pixels[at+x]=horizon_mix(pixels[at+x],surface,29);
        }
    }
    horizon_notice_icon(24,top+7,accent,surface);
    text_fit(50,top+7,notice_app[0]?notice_app:"Notification",width-54,1,accent);
    if(notification[0]){
        text_lines(24,top+29,notification,width-24,2,2,fg);
    }else if(notice_title[0]){
        text_fit(24,top+25,notice_title,width-24,2,fg);
        text_lines(24,top+44,notice_body,width-24,2,1,body_color);
    }else{
        text_lines(24,top+29,notice_body,width-24,2,2,fg);
    }
    if(lifetime>0){
        rect(25,top+height-5,width-26,2,border);
        if(bar>0) rect(25,top+height-5,bar,2,accent);
    }
}

static void horizon_draw(const struct tm *clock,unsigned int phase,time_t epoch){
    HorizonTiming timing=horizon_timing(epoch,phase);
    int scene=timing.scene;
    int format=cfg.clock_format?cfg.clock_format:face.time_format;
    int only=face.hour_only && !clock->tm_min;
    int hour=clock->tm_hour,i;
    char label[32];
    uint16_t fg=rgb(255,247,230),accent=horizon_accent(timing,0);
    const uint16_t *image;
#ifdef FRACTURE_RENDER_ONLY
    image=wallpaper;
#else
    if(horizon_menu_cache) horizon_drop_menu();
    horizon_load(scene,horizon_look(horizon_weather_code()));
    image=horizon_image;
#endif
    if(image){
#ifndef FRACTURE_RENDER_ONLY
        if(!horizon_crossfade(timing))
#endif
            memcpy(pixels,image,sizeof pixels);
        horizon_celestial(horizon_day(epoch,phase),timing,horizon_look(horizon_weather_code())!=HORIZON_CLEAR);
        horizon_atmosphere(scene,phase);
    }else rect(0,0,W,H,face_color(face.background));
    if(format==12){hour%=12;if(!hour) hour=12;}
    for(i=0;i<(only?2:4);i++){
        int *r=face.digit[i],pair=i<2?hour:clock->tm_min;
        int x=only?r[0]+(W-face.digit[1][0]-face.digit[1][2]-face.digit[0][0])/2:r[0];
        face_digit(i%2?pair%10:pair/10,x,r[1],r[2],r[3],
                   face_color(i<2?face.hour_color:face.minute_color),!face.weight);
    }
    if(face.colon && !only && (!face.blink || clock->tm_sec%2==0)){
        for(i=0;i<2;i++) rounded(face.colon_x,face.colon_y+i*face.colon_gap,
                                 face.colon_size,face.colon_size,face.colon_size/2,accent);
    }
    if(face.show_date){
        strftime(label,sizeof label,"%a %d %b",clock);
        text(face.date_x,face.date_y,label,face.date_scale,fg);
    }
    if(format==12 && (cfg.clock_format==12 || face.show_ampm))
        text(149,10,clock->tm_hour<12?"AM":"PM",1,fg);
    if(face.show_seconds){
        snprintf(label,sizeof label,"%02d",clock->tm_sec);
        text(format==12?180:151,10,label,1,fg);
    }
    horizon_weather(scene==HORIZON_NIGHT,fg);
    if(notice_live()) horizon_notice(scene,fg,accent);
    else if(activity_count() || metric_count() || (weather_live() && weather_warning))
        status_draw(H-status_height());
    else if(media_live() && media_title[0]) horizon_music(fg,accent,clock->tm_sec);
}
