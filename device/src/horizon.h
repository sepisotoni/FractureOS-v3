/* The four frames in ui/horizon.bin are in sheet order. Only the current
 * landscape occupies RAM. The PC preview receives it via the wallpaper asset. */
enum HorizonScene { HORIZON_SUNSET, HORIZON_NIGHT, HORIZON_DAWN, HORIZON_DAY };
enum { HORIZON_FPS=8, HORIZON_FADE_SECONDS=4 };

static int horizon_enabled(void){
    return face_ready && !strcmp(cfg.face,"horizon") && !face.studio_layout &&
           !face.layout && effective_profile()!=2;
}

static int horizon_scene(int hour){
    if(hour<5 || hour>=20) return HORIZON_NIGHT;
    if(hour<8) return HORIZON_DAWN;
    if(hour<17) return HORIZON_DAY;
    return HORIZON_SUNSET;
}

/* Position in the current local day at the animation's presentation rate. */
static unsigned int horizon_clock(struct tm *clock){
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
    localtime_at(clock,epoch);
    return (clock->tm_hour*3600+clock->tm_min*60+clock->tm_sec)*HORIZON_FPS+
           usec/(1000000/HORIZON_FPS);
}

/* Blend the RGB565 channels together in two packed lanes. */
static uint16_t horizon_mix(uint16_t from,uint16_t to,unsigned int strength){
    const unsigned int mask=0x07e0f81f;
    unsigned int a=(from|((unsigned int)from<<16))&mask;
    unsigned int b=(to|((unsigned int)to<<16))&mask;
    unsigned int mix=((a*(32-strength)+b*strength)>>5)&mask;
    return (uint16_t)(mix|(mix>>16));
}

#ifndef FRACTURE_RENDER_ONLY
static uint16_t *horizon_image;
static uint16_t *horizon_departing;
static unsigned long horizon_hash;
static int horizon_loaded=-1;
static int horizon_departing_scene=-1;

static void horizon_release_departing(void){
    free(horizon_departing);
    horizon_departing=NULL;
    horizon_departing_scene=-1;
}

static void horizon_release(void){
    free(horizon_image);
    horizon_image=NULL;
    horizon_hash=0;
    horizon_loaded=-1;
    horizon_release_departing();
}

static uint16_t *horizon_read(int scene){
    char path[680];
    FILE *file;
    uint16_t *image=NULL;
    snprintf(path,sizeof path,"%s/../ui/horizon.bin",assets_path);
    file=fopen(path,"rb");
    if(!file) return NULL;
    if(!fseek(file,scene*(long)sizeof pixels,SEEK_SET)){
        image=malloc(sizeof pixels);
        if(image && fread(image,sizeof pixels,1,file)!=1){
            free(image);
            image=NULL;
        }
    }
    fclose(file);
    return image;
}

static void horizon_load(int scene){
    if(scene==horizon_loaded) return;
    horizon_release();
    horizon_loaded=scene;
    horizon_image=horizon_read(scene);
    if(horizon_image) horizon_hash=content_hash((const unsigned char *)horizon_image,sizeof pixels);
}

static int horizon_crossfade(const struct tm *clock,unsigned int phase){
    int previous=horizon_scene((clock->tm_hour+23)%24);
    unsigned int step=phase%(3600*HORIZON_FPS);
    unsigned int strength;
    int i;
    if(!horizon_image||previous==horizon_loaded||step>=HORIZON_FPS*HORIZON_FADE_SECONDS){
        if(horizon_departing_scene>=0) horizon_release_departing();
        return 0;
    }
    if(horizon_departing_scene!=previous){
        horizon_release_departing();
        horizon_departing_scene=previous;
        horizon_departing=horizon_read(previous);
    }
    if(!horizon_departing) return 0;
    /* Smoothstep on a 0..32 scale with one blend level per frame. */
    strength=(step*step*(96-2*step)+512)/1024;
    for(i=0;i<W*H;i++) pixels[i]=horizon_mix(horizon_departing[i],horizon_image[i],strength);
    return 1;
}

static uint16_t *home_wallpaper(unsigned long *hash){
    if(horizon_enabled()){
        struct tm clock;
        localtime_now(&clock);
        horizon_load(horizon_scene(clock.tm_hour));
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

static void horizon_rain(unsigned int frame,int heavy,int snow){
    int i;
    uint32_t seed=576137u;
    uint16_t shade=snow?rgb(229,239,255):rgb(170,198,241);
    for(i=0;i<(heavy?74:40);i++){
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
        for(j=0;j<(heavy?7:5);j++) horizon_light(x-j/2,y+j,shade,5+j);
    }
}

static void horizon_atmosphere(int scene,unsigned int phase){
    static const uint16_t stars[][2]={{137,21},{171,12},{210,26},{204,54},
                                          {222,112},{171,93},{283,40},{65,122}};
    static const unsigned char lake[][2]={{183,179},{207,182},{255,178},{232,185},{194,190}};
    unsigned int i;
    int code=weather_visible()?weather_code:0;
    int storm=code>=95;
    int snow=(code>=71&&code<=77)||code==85||code==86;
    int rain=(code>=51&&code<=67)||(code>=80&&code<=82)||storm;
    int fog=code==45||code==48;
    if(scene==HORIZON_NIGHT&&!storm&&!fog&&!rain&&!snow){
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

static void horizon_draw(const struct tm *clock,unsigned int phase){
    static const unsigned long accents[]={0xff8854,0x83d9ff,0xffae85,0xffda78};
    int scene=horizon_scene(clock->tm_hour);
    int format=cfg.clock_format?cfg.clock_format:face.time_format;
    int only=face.hour_only && !clock->tm_min;
    int hour=clock->tm_hour,i;
    char label[32];
    uint16_t fg=rgb(255,247,230),accent=face_color(accents[scene]);
    const uint16_t *image;
#ifdef FRACTURE_RENDER_ONLY
    image=wallpaper;
#else
    horizon_load(scene);
    image=horizon_image;
#endif
    if(image){
#ifndef FRACTURE_RENDER_ONLY
        if(!horizon_crossfade(clock,phase))
#endif
            memcpy(pixels,image,sizeof pixels);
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
    if(notice_live()) notice_draw(H-96);
    else if(activity_count() || metric_count() || (weather_live() && weather_warning))
        status_draw(H-status_height());
    else if(media_live() && media_title[0]) horizon_music(fg,accent,clock->tm_sec);
}
